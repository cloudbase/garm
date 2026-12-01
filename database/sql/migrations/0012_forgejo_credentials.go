// Copyright 2026 Cloudbase Solutions SRL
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

package migrations

import (
	"fmt"

	"github.com/go-gormigrate/gormigrate/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/cloudbase/garm/params"
)

type user0012 struct {
	ID uuid.UUID `gorm:"type:uuid;primary_key;"`
}

func (user0012) TableName() string { return "users" }

type githubEndpoint0012 struct {
	Name string `gorm:"type:varchar(64);primary_key;"`
}

func (githubEndpoint0012) TableName() string { return "github_endpoints" }

type repository0012 struct {
	ForgejoCredentialsID *uint `gorm:"index"`
}

func (repository0012) TableName() string { return "repositories" }

type organization0012 struct {
	ForgejoCredentialsID *uint `gorm:"index"`
}

func (organization0012) TableName() string { return "organizations" }

type forgeInstance0012 struct {
	ForgejoCredentialsID *uint `gorm:"index"`
}

func (forgeInstance0012) TableName() string { return "forge_instances" }

type forgejoCredentials0012 struct {
	gorm.Model

	Name   string     `gorm:"index:idx_forgejo_credentials,unique,expression:LOWER(name);type:varchar(64)"`
	UserID *uuid.UUID `gorm:"type:uuid;index:idx_forgejo_credentials,unique"`
	User   user0012   `gorm:"foreignKey:UserID"`

	Description string               `gorm:"type:text"`
	AuthType    params.ForgeAuthType `gorm:"index"`
	Payload     []byte

	Endpoint     githubEndpoint0012 `gorm:"foreignKey:EndpointName"`
	EndpointName *string            `gorm:"type:varchar(64);index"`

	Repositories   []repository0012    `gorm:"foreignKey:ForgejoCredentialsID"`
	Organizations  []organization0012  `gorm:"foreignKey:ForgejoCredentialsID"`
	ForgeInstances []forgeInstance0012 `gorm:"foreignKey:ForgejoCredentialsID"`
}

func (forgejoCredentials0012) TableName() string { return "forgejo_credentials" }

func init() {
	Register(&gormigrate.Migration{
		ID: "0012_forgejo_credentials",
		Migrate: func(tx *gorm.DB) error {
			migrate := func() error {
				if err := tx.AutoMigrate(
					&forgejoCredentials0012{},
					&repository0012{},
					&organization0012{},
					&forgeInstance0012{},
				); err != nil {
					return fmt.Errorf("adding forgejo credentials: %w", err)
				}
				return nil
			}

			if tx.Name() != "sqlite" {
				return migrate()
			}

			// Adding the constraint rebuilds the table on SQLite. The new
			// column is NULL everywhere, which means the added constraint
			// cannot be violated.
			return sqliteTableRebuild(tx, []string{"repositories", "organizations", "forge_instances"}, migrate)
		},
	})
}
