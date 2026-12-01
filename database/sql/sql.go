// Copyright 2022 Cloudbase Solutions SRL
//
//    Licensed under the Apache License, Version 2.0 (the "License"); you may
//    not use this file except in compliance with the License. You may obtain
//    a copy of the License at
//
//         http://www.apache.org/licenses/LICENSE-2.0
//
//    Unless required by applicable law or agreed to in writing, software
//    distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
//    WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
//    License for the specific language governing permissions and limitations
//    under the License.

// Concurrency invariant: read-modify-write transactions in this package take a
// row lock via SELECT ... FOR UPDATE (clause.Locking{Strength: "UPDATE"}) to
// serialize concurrent updates of the same row and prevent lost updates. On a
// single-writer backend (SQLite) the lock is effectively a no-op, but it is
// load-bearing on any backend that permits concurrent writers — do not remove it.
package sql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	commonParams "github.com/cloudbase/garm-provider-common/params"
	"github.com/cloudbase/garm/auth"
	"github.com/cloudbase/garm/config"
	"github.com/cloudbase/garm/database/common"
	"github.com/cloudbase/garm/database/sql/migrations"
	"github.com/cloudbase/garm/database/watcher"
	"github.com/cloudbase/garm/internal/templates"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/util/appdefaults"
)

const (
	repositoryFieldName    string = "Repository"
	organizationFieldName  string = "Organization"
	enterpriseFieldName    string = "Enterprise"
	forgeInstanceFieldName string = "ForgeInstance"
)

// newDBConn returns a new gorm db connection, given the config and the
// purpose the connection is opened for. The purpose selects the query timeout
// profile. See config.ConnPurpose.
func newDBConn(dbCfg config.Database, purpose config.ConnPurpose) (conn *gorm.DB, err error) {
	dbType, connURI, err := dbCfg.GormParams(purpose)
	if err != nil {
		return nil, fmt.Errorf("error getting DB URI string: %w", err)
	}

	gormConfig := &gorm.Config{
		TranslateError: true,
	}
	if !dbCfg.Debug {
		gormConfig.Logger = logger.Default.LogMode(logger.Silent)
	}

	switch dbType {
	case config.SQLiteBackend:
		conn, err = gorm.Open(sqlite.Open(connURI), gormConfig)
	case config.PostgreSQLBackend:
		conn, err = gorm.Open(postgres.Open(connURI), gormConfig)
	}
	if err != nil {
		return nil, fmt.Errorf("error connecting to database: %w", err)
	}

	if dbCfg.Debug {
		conn = conn.Debug()
	}

	return conn, nil
}

// openMigrationConn opens a connection for schema migrations and returns it
// with a function that closes it again. Migrations get their own connection so
// the runtime statement and lock timeouts cannot abort an AutoMigrate over a
// large table.
func openMigrationConn(ctx context.Context, cfg config.Database) (*gorm.DB, func(), error) {
	conn, err := newDBConn(cfg, config.ConnPurposeMigration)
	if err != nil {
		return nil, nil, fmt.Errorf("error creating migration DB connection: %w", err)
	}

	sqlDB, err := conn.DB()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get underlying migration database connection: %w", err)
	}
	// Migrations are single threaded.
	sqlDB.SetMaxOpenConns(1)

	return conn, func() {
		if err := sqlDB.Close(); err != nil {
			slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to close migration DB connection")
		}
	}, nil
}

// runSchemaMigrations brings the schema up to date over connections it opens
// and closes itself, before any runtime connection exists.
func runSchemaMigrations(ctx context.Context, cfg config.Database) error {
	conn, closeConn, err := openMigrationConn(ctx, cfg)
	if err != nil {
		return err
	}
	defer closeConn()

	// On PostgreSQL the file object tables live in the main database. SQLite
	// keeps them in a separate file to avoid WAL contention.
	objectsConn := conn
	if cfg.DbBackend == config.SQLiteBackend {
		objectsCfg, err := cfg.SQLiteBlobDatabaseConfig()
		if err != nil {
			return fmt.Errorf("failed to get blob DB config: %w", err)
		}
		objectsMigrationConn, closeObjectsConn, err := openMigrationConn(ctx, objectsCfg)
		if err != nil {
			return err
		}
		defer closeObjectsConn()
		objectsConn = objectsMigrationConn
	}

	return migrateSchema(ctx, conn, objectsConn)
}

func NewSQLStore(ctx context.Context, cfg config.Database) (common.Store, error) {
	// The schema is migrated before any runtime connection exists, over
	// connections that runSchemaMigrations opens and closes itself.
	if err := runSchemaMigrations(ctx, cfg); err != nil {
		return nil, fmt.Errorf("error migrating database: %w", err)
	}

	conn, err := newDBConn(cfg, config.ConnPurposeRuntime)
	if err != nil {
		return nil, fmt.Errorf("error creating DB connection: %w", err)
	}
	producer, err := watcher.RegisterProducer(ctx, "sql")
	if err != nil {
		return nil, fmt.Errorf("error registering producer: %w", err)
	}

	sqlDB, err := conn.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying database connection: %w", err)
	}

	// SQLite only supports one concurrent writer per database file.
	// Limit the pool to a single connection to prevent deadlocks with _txlock=immediate.
	if cfg.DbBackend == config.SQLiteBackend {
		sqlDB.SetMaxOpenConns(1)
	}

	if cfg.DbBackend == config.PostgreSQLBackend {
		sqlDB.SetMaxOpenConns(cfg.PostgreSQL.MaxOpenConns)
		sqlDB.SetMaxIdleConns(cfg.PostgreSQL.MaxIdleConns)
		sqlDB.SetConnMaxLifetime(time.Duration(cfg.PostgreSQL.ConnMaxLifetimeMins) * time.Minute)
		sqlDB.SetConnMaxIdleTime(time.Duration(cfg.PostgreSQL.ConnMaxIdleTimeSecs) * time.Second)
	}

	db := &sqlDatabase{
		conn:     conn,
		sqlDB:    sqlDB,
		ctx:      ctx,
		cfg:      cfg,
		producer: producer,
	}

	switch cfg.DbBackend {
	case config.SQLiteBackend:
		// SQLite uses a separate file for blobs to avoid WAL contention during large writes.
		objectsCfg, err := cfg.SQLiteBlobDatabaseConfig()
		if err != nil {
			return nil, fmt.Errorf("failed to get blob DB config: %w", err)
		}

		objectsConn, err := newDBConn(objectsCfg, config.ConnPurposeRuntime)
		if err != nil {
			return nil, fmt.Errorf("error creating objects DB connection: %w", err)
		}

		objectsSQLDB, err := objectsConn.DB()
		if err != nil {
			return nil, fmt.Errorf("failed to get underlying objects database connection: %w", err)
		}
		objectsSQLDB.SetMaxOpenConns(1)
		db.objectsConn = objectsConn
		db.objectsSQLDB = objectsSQLDB
	case config.PostgreSQLBackend:
		// PostgreSQL reuses the main connection — no separate DB needed for blobs.
		db.objectsConn = conn
	}

	if err := db.seedDefaults(ctx); err != nil {
		return nil, fmt.Errorf("error seeding database: %w", err)
	}

	if cfg.DbBackend == config.SQLiteBackend {
		go db.startSQLiteMaintenance()
	}

	return db, nil
}

type sqlDatabase struct {
	conn  *gorm.DB
	sqlDB *sql.DB

	// objectsConn is a separate GORM connection to the objects database
	objectsConn  *gorm.DB
	objectsSQLDB *sql.DB

	ctx      context.Context
	cfg      config.Database
	producer common.Producer
}

// startSQLiteMaintenance runs periodic WAL checkpoint and VACUUM on both the
// main database and the objects database (if present). This reclaims disk space
// from deleted rows/blobs and keeps the WAL file from growing unbounded.
func (s *sqlDatabase) startSQLiteMaintenance() {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.runSQLiteMaintenance(s.ctx, s.conn, "main")
			if s.objectsConn != nil {
				s.runSQLiteMaintenance(s.ctx, s.objectsConn, "objects")
			}
		}
	}
}

func (s *sqlDatabase) runSQLiteMaintenance(ctx context.Context, conn *gorm.DB, dbName string) {
	conn = conn.WithContext(ctx)
	if err := conn.Exec("PRAGMA wal_checkpoint(TRUNCATE)").Error; err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to checkpoint WAL", "database", dbName)
	}
	if err := conn.Exec("PRAGMA incremental_vacuum").Error; err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to incremental vacuum database", "database", dbName)
	}
}

func (s *sqlDatabase) ensureGithubEndpoint(ctx context.Context) error {
	// Create the default Github endpoint.
	createEndpointParams := params.CreateGithubEndpointParams{
		Name:          "github.com",
		Description:   "The github.com endpoint",
		APIBaseURL:    appdefaults.GithubDefaultBaseURL,
		BaseURL:       appdefaults.DefaultGithubURL,
		UploadBaseURL: appdefaults.GithubDefaultUploadBaseURL,
	}

	var epCount int64
	if err := s.conn.WithContext(ctx).Model(&GithubEndpoint{}).Count(&epCount).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("error counting github endpoints: %w", err)
		}
	}

	if epCount == 0 {
		if _, err := s.CreateGithubEndpoint(ctx, createEndpointParams); err != nil {
			if !errors.Is(err, runnerErrors.ErrDuplicateEntity) {
				return fmt.Errorf("error creating default github endpoint: %w", err)
			}
		}
	}

	return nil
}

// fileObjectMigrationOptions tracks file-object migrations in a dedicated
// "file_object_migrations" table so the file-object migration history does
// not collide with the main migration history when both run on the same
// database connection (e.g. PostgreSQL). For the upgrade path from versions
// that used gormigrate's default table name, see migrateLegacyFileObjectTracking.
var fileObjectMigrationOptions = &gormigrate.Options{
	TableName:                 "file_object_migrations",
	IDColumnName:              gormigrate.DefaultOptions.IDColumnName,
	IDColumnSize:              gormigrate.DefaultOptions.IDColumnSize,
	UseTransaction:            gormigrate.DefaultOptions.UseTransaction,
	ValidateUnknownMigrations: gormigrate.DefaultOptions.ValidateUnknownMigrations,
}

func migrateFileObjects(ctx context.Context, conn, objectsConn *gorm.DB) error {
	if objectsConn == nil {
		return nil
	}
	if err := migrateLegacyFileObjectTracking(ctx, conn, objectsConn); err != nil {
		return fmt.Errorf("error migrating legacy file object tracking table: %w", err)
	}
	m := gormigrate.New(objectsConn, fileObjectMigrationOptions, migrations.AllFileObjects())
	if !objectsConn.Migrator().HasTable("file_objects") {
		// See migrateSchema for why InitSchema is only used on empty databases.
		m.InitSchema(func(tx *gorm.DB) error {
			return tx.AutoMigrate(&FileObject{}, &FileBlob{}, &FileObjectTag{})
		})
	}

	if err := m.Migrate(); err != nil {
		return fmt.Errorf("error running file objects migrations: %w", err)
	}

	return nil
}

// migrateLegacyFileObjectTracking renames the pre-PostgreSQL "migrations"
// tracking table in the objects DB to "file_object_migrations" so file-object
// migration history is preserved across the rename. Only runs when objectsConn
// is a separate DB (SQLite); on PostgreSQL objectsConn == conn and the
// "migrations" table belongs to the main migrator and must not be touched.
//
// Without this shim, an existing SQLite install upgrading from a version that
// predates fileObjectMigrationOptions would find file_object_migrations empty,
// trigger gormigrate's InitSchema, and mark every registered migration as
// already applied without running its SQL. DDL that reshapes existing schema
// (e.g. 0002's swap of idx_fileobject_tags_tag to a functional LOWER(tag)
// index) would be silently skipped, and the risk would compound with every
// new file-object migration added to the branch.
func migrateLegacyFileObjectTracking(ctx context.Context, conn, objectsConn *gorm.DB) error {
	if objectsConn == conn {
		return nil
	}
	objectsConn = objectsConn.WithContext(ctx)
	migrator := objectsConn.Migrator()
	if migrator.HasTable("file_object_migrations") {
		return nil
	}
	if !migrator.HasTable("migrations") {
		return nil
	}
	return objectsConn.Exec("ALTER TABLE migrations RENAME TO file_object_migrations").Error
}

func (s *sqlDatabase) ensureTemplates(ctx context.Context, migrateTemplates bool) error {
	if !migrateTemplates {
		return nil
	}
	// make sure we have a default forge/OSType template.
	githubWindowsData, err := templates.GetTemplateContent(commonParams.Windows, params.GithubEndpointType)
	if err != nil {
		return fmt.Errorf("failed to get windows template for github: %w", err)
	}

	githubLinuxData, err := templates.GetTemplateContent(commonParams.Linux, params.GithubEndpointType)
	if err != nil {
		return fmt.Errorf("failed to get linux template for github: %w", err)
	}

	giteaLinuxData, err := templates.GetTemplateContent(commonParams.Linux, params.GiteaEndpointType)
	if err != nil {
		return fmt.Errorf("failed to get linux template for gitea: %w", err)
	}

	giteaWindowsData, err := templates.GetTemplateContent(commonParams.Windows, params.GiteaEndpointType)
	if err != nil {
		return fmt.Errorf("failed to get windows template for gitea: %w", err)
	}

	forgejoLinuxData, err := templates.GetTemplateContent(commonParams.Linux, params.ForgejoEndpointType)
	if err != nil {
		return fmt.Errorf("failed to get linux template for forgejo: %w", err)
	}

	adminCtx := auth.GetAdminContext(ctx)

	githubWindowsParams := params.CreateTemplateParams{
		Name:        "github_windows",
		Description: "Default Windows runner install template for GitHub",
		OSType:      commonParams.Windows,
		ForgeType:   params.GithubEndpointType,
		Data:        githubWindowsData,
		IsSystem:    true,
	}
	if _, err := s.CreateTemplate(adminCtx, githubWindowsParams); err != nil {
		return fmt.Errorf("failed to create github windows template: %w", err)
	}

	githubLinuxParams := params.CreateTemplateParams{
		Name:        "github_linux",
		Description: "Default Linux runner install template for GitHub",
		OSType:      commonParams.Linux,
		ForgeType:   params.GithubEndpointType,
		Data:        githubLinuxData,
		IsSystem:    true,
	}
	if _, err := s.CreateTemplate(adminCtx, githubLinuxParams); err != nil {
		return fmt.Errorf("failed to create github linux template: %w", err)
	}

	giteaLinuxParams := params.CreateTemplateParams{
		Name:        "gitea_linux",
		Description: "Default Linux runner install template for Gitea",
		OSType:      commonParams.Linux,
		ForgeType:   params.GiteaEndpointType,
		Data:        giteaLinuxData,
		IsSystem:    true,
	}
	if _, err := s.CreateTemplate(adminCtx, giteaLinuxParams); err != nil {
		return fmt.Errorf("failed to create gitea linux template: %w", err)
	}

	giteaWindowsParams := params.CreateTemplateParams{
		Name:        "gitea_windows",
		Description: "Default Windows runner install template for Gitea",
		OSType:      commonParams.Windows,
		ForgeType:   params.GiteaEndpointType,
		Data:        giteaWindowsData,
		IsSystem:    true,
	}
	if _, err := s.CreateTemplate(adminCtx, giteaWindowsParams); err != nil {
		return fmt.Errorf("failed to create gitea windows template: %w", err)
	}

	forgejoLinuxParams := params.CreateTemplateParams{
		Name:        "forgejo_linux",
		Description: "Default Linux runner install template for Forgejo",
		OSType:      commonParams.Linux,
		ForgeType:   params.ForgejoEndpointType,
		Data:        forgejoLinuxData,
		IsSystem:    true,
	}
	if _, err := s.CreateTemplate(adminCtx, forgejoLinuxParams); err != nil {
		return fmt.Errorf("failed to create forgejo linux template: %w", err)
	}

	return nil
}

func initSchema(tx *gorm.DB) error {
	if err := tx.AutoMigrate(
		&User{},
		&GithubEndpoint{},
		&GithubCredentials{},
		&GiteaCredentials{},
		&ForgejoCredentials{},
		&Tag{},
		&Template{},
		&Proxy{},
		&Pool{},
		&Repository{},
		&Organization{},
		&Enterprise{},
		&ForgeInstance{},
		&EnterpriseEvent{},
		&OrganizationEvent{},
		&RepositoryEvent{},
		&ForgeInstanceEvent{},
		&Address{},
		&InstanceStatusUpdate{},
		&Instance{},
		&ControllerInfo{},
		&WorkflowJob{},
		&ScaleSet{},
		&ScaleSetJob{},
	); err != nil {
		return fmt.Errorf("error running auto migrate: %w", err)
	}
	return nil
}

// migrateDB brings the schema up to date using schemaConn, then seeds default
// data over the runtime connection. Only the schema work needs to escape the
// runtime query timeouts. The seeding is a handful of small statements.
// migrateSchema brings the schema up to date over the given connections.
// objectsConn is where the file object tables live, which is the same
// connection on PostgreSQL and a separate database on SQLite.
func migrateSchema(ctx context.Context, conn, objectsConn *gorm.DB) error {
	m := gormigrate.New(conn, gormigrate.DefaultOptions, migrations.All())
	if !conn.Migrator().HasTable("users") {
		// Empty database; create the schema in one step. A populated
		// database without migration records predates gormigrate (v0.2.1
		// or older) and must run the numbered migrations instead: its
		// schema matches the 0001_baseline marker, and 0002 onwards bring
		// it up to date.
		m.InitSchema(initSchema)
	}

	if err := m.Migrate(); err != nil {
		return fmt.Errorf("error running migrations: %w", err)
	}

	if err := migrateFileObjects(ctx, conn, objectsConn); err != nil {
		return fmt.Errorf("error migrating file objects: %w", err)
	}

	return nil
}

// seedDefaults creates the rows a fresh install needs. It runs over the
// store's own connection, since it goes through the normal store methods.
func (s *sqlDatabase) seedDefaults(ctx context.Context) error {
	if err := s.ensureGithubEndpoint(ctx); err != nil {
		return fmt.Errorf("error ensuring github endpoint: %w", err)
	}

	var tplCount int64
	s.conn.WithContext(ctx).Model(&Template{}).Count(&tplCount)
	if err := s.ensureTemplates(ctx, tplCount == 0); err != nil {
		return fmt.Errorf("failed to create default templates: %w", err)
	}

	return nil
}
