// Copyright 2025 Cloudbase Solutions SRL
//
//	Licensed under the Apache License, Version 2.0 (the "License"); you may
//	not use this file except in compliance with the License. You may obtain
//	a copy of the License at
//
//	     http://www.apache.org/licenses/LICENSE-2.0
//
//	Unless required by applicable law or agreed to in writing, software
//	distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
//	WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
//	License for the specific language governing permissions and limitations
//	under the License.

package cmd

import (
	"fmt"
	"strconv"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/spf13/cobra"

	apiClientCreds "github.com/cloudbase/garm/client/credentials"
	"github.com/cloudbase/garm/cmd/garm-cli/common"
	"github.com/cloudbase/garm/params"
)

// forgejoCredentialsCmd represents the forgejo credentials command
var forgejoCredentialsCmd = &cobra.Command{
	Use:     "credentials",
	Aliases: []string{"creds"},
	Short:   "Manage forgejo credentials",
	Long: `Manage Forgejo credentials stored in GARM.

This command allows you to add, update, list and delete Forgejo credentials.`,
	Run: nil,
}

var forgejoCredentialsListCmd = &cobra.Command{
	Use:          "list",
	Aliases:      []string{"ls"},
	Short:        "List configured forgejo credentials",
	Long:         `List the names of the forgejo personal access tokens available to the garm.`,
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, _ []string) error {
		if needsInit {
			return errNeedsInitError
		}

		listCredsReq := apiClientCreds.NewListForgejoCredentialsParams()
		response, err := apiCli.Credentials.ListForgejoCredentials(listCredsReq, authToken)
		if err != nil {
			return err
		}
		formatForgejoCredentials(response.Payload)
		return nil
	},
}

var forgejoCredentialsShowCmd = &cobra.Command{
	Use:          "show",
	Aliases:      []string{"get"},
	Short:        "Show details of a configured forgejo credential",
	Long:         `Show the details of a configured forgejo credential.`,
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, args []string) error {
		if needsInit {
			return errNeedsInitError
		}

		if len(args) < 1 {
			return fmt.Errorf("missing required argument: credential ID")
		}

		credID, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid credential ID: %s", args[0])
		}
		showCredsReq := apiClientCreds.NewGetForgejoCredentialsParams().WithID(credID)
		response, err := apiCli.Credentials.GetForgejoCredentials(showCredsReq, authToken)
		if err != nil {
			return err
		}
		formatOneForgejoCredential(response.Payload)
		return nil
	},
}

var forgejoCredentialsUpdateCmd = &cobra.Command{
	Use:          "update",
	Short:        "Update a forgejo credential",
	Long:         "Update a forgejo credential",
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, args []string) error {
		if needsInit {
			return errNeedsInitError
		}

		if len(args) < 1 {
			return fmt.Errorf("missing required argument: credential ID")
		}

		if len(args) > 1 {
			return fmt.Errorf("too many arguments")
		}

		credID, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid credential ID: %s", args[0])
		}

		updateParams, err := parseForgejoCredentialsUpdateParams()
		if err != nil {
			return err
		}

		updateCredsReq := apiClientCreds.NewUpdateForgejoCredentialsParams().WithID(credID)
		updateCredsReq.Body = updateParams

		response, err := apiCli.Credentials.UpdateForgejoCredentials(updateCredsReq, authToken)
		if err != nil {
			return err
		}
		formatOneForgejoCredential(response.Payload)
		return nil
	},
}

var forgejoCredentialsDeleteCmd = &cobra.Command{
	Use:          "delete",
	Aliases:      []string{"remove", "rm"},
	Short:        "Delete a forgejo credential",
	Long:         "Delete a forgejo credential",
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, args []string) error {
		if needsInit {
			return errNeedsInitError
		}

		if len(args) < 1 {
			return fmt.Errorf("missing required argument: credential ID")
		}

		if len(args) > 1 {
			return fmt.Errorf("too many arguments")
		}

		credID, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid credential ID: %s", args[0])
		}

		deleteCredsReq := apiClientCreds.NewDeleteForgejoCredentialsParams().WithID(credID)
		if err := apiCli.Credentials.DeleteForgejoCredentials(deleteCredsReq, authToken); err != nil {
			return err
		}
		return nil
	},
}

var forgejoCredentialsAddCmd = &cobra.Command{
	Use:          "add",
	Short:        "Add a forgejo credential",
	Long:         "Add a forgejo credential",
	SilenceUsage: true,
	RunE: func(_ *cobra.Command, args []string) error {
		if needsInit {
			return errNeedsInitError
		}

		if len(args) > 0 {
			return fmt.Errorf("too many arguments")
		}

		addParams, err := parseForgejoCredentialsAddParams()
		if err != nil {
			return err
		}

		addCredsReq := apiClientCreds.NewCreateForgejoCredentialsParams()
		addCredsReq.Body = addParams

		response, err := apiCli.Credentials.CreateForgejoCredentials(addCredsReq, authToken)
		if err != nil {
			return err
		}
		formatOneForgejoCredential(response.Payload)
		return nil
	},
}

func init() {
	forgejoCredentialsUpdateCmd.Flags().StringVar(&credentialsName, "name", "", "Name of the credential")
	forgejoCredentialsUpdateCmd.Flags().StringVar(&credentialsDescription, "description", "", "Description of the credential")
	forgejoCredentialsUpdateCmd.Flags().StringVar(&credentialsOAuthToken, "pat-oauth-token", "", "If the credential is a personal access token, the OAuth token")

	forgejoCredentialsListCmd.Flags().BoolVarP(&long, "long", "l", false, "Include additional info.")

	forgejoCredentialsAddCmd.Flags().StringVar(&credentialsName, "name", "", "Name of the credential")
	forgejoCredentialsAddCmd.Flags().StringVar(&credentialsDescription, "description", "", "Description of the credential")
	forgejoCredentialsAddCmd.Flags().StringVar(&credentialsOAuthToken, "pat-oauth-token", "", "If the credential is a personal access token, the OAuth token")
	forgejoCredentialsAddCmd.Flags().StringVar(&credentialsType, "auth-type", "", "The type of the credential")
	forgejoCredentialsAddCmd.Flags().StringVar(&credentialsEndpoint, "endpoint", "", "The endpoint to associate the credential with")

	forgejoCredentialsAddCmd.MarkFlagRequired("name")
	forgejoCredentialsAddCmd.MarkFlagRequired("auth-type")
	forgejoCredentialsAddCmd.MarkFlagRequired("description")
	forgejoCredentialsAddCmd.MarkFlagRequired("endpoint")

	forgejoCredentialsCmd.AddCommand(
		forgejoCredentialsListCmd,
		forgejoCredentialsShowCmd,
		forgejoCredentialsUpdateCmd,
		forgejoCredentialsDeleteCmd,
		forgejoCredentialsAddCmd,
	)
	forgejoCmd.AddCommand(forgejoCredentialsCmd)
}

func parseForgejoCredentialsAddParams() (ret params.CreateForgejoCredentialsParams, err error) {
	ret.Name = credentialsName
	ret.Description = credentialsDescription
	ret.AuthType = params.ForgeAuthType(credentialsType)
	ret.Endpoint = credentialsEndpoint
	switch ret.AuthType {
	case params.ForgeAuthTypePAT:
		ret.PAT.OAuth2Token = credentialsOAuthToken
	default:
		return params.CreateForgejoCredentialsParams{}, fmt.Errorf("invalid auth type: %s (supported are: pat)", credentialsType)
	}

	return ret, nil
}

func parseForgejoCredentialsUpdateParams() (params.UpdateForgejoCredentialsParams, error) {
	var updateParams params.UpdateForgejoCredentialsParams

	if credentialsName != "" {
		updateParams.Name = &credentialsName
	}

	if credentialsDescription != "" {
		updateParams.Description = &credentialsDescription
	}

	if credentialsOAuthToken != "" {
		if updateParams.PAT == nil {
			updateParams.PAT = &params.GithubPAT{}
		}
		updateParams.PAT.OAuth2Token = credentialsOAuthToken
	}

	return updateParams, nil
}

func formatForgejoCredentials(creds []params.ForgeCredentials) {
	if outputFormat == common.OutputFormatJSON {
		printAsJSON(creds)
		return
	}
	t := table.NewWriter()
	header := table.Row{"ID", "Name", "Description", "Base URL", "API URL", "Type"}
	if long {
		header = append(header, "Created At", "Updated At")
	}
	t.AppendHeader(header)
	for _, val := range creds {
		row := table.Row{val.ID, val.Name, val.Description, val.BaseURL, val.APIBaseURL, val.AuthType}
		if long {
			row = append(row, val.CreatedAt, val.UpdatedAt)
		}
		t.AppendRow(row)
		t.AppendSeparator()
	}
	fmt.Println(t.Render())
}

func formatOneForgejoCredential(cred params.ForgeCredentials) {
	if outputFormat == common.OutputFormatJSON {
		printAsJSON(cred)
		return
	}
	t := table.NewWriter()
	header := table.Row{"Field", "Value"}
	t.AppendHeader(header)

	t.AppendRow(table.Row{"ID", cred.ID})
	t.AppendRow(table.Row{"Created At", cred.CreatedAt})
	t.AppendRow(table.Row{"Updated At", cred.UpdatedAt})
	t.AppendRow(table.Row{"Name", cred.Name})
	t.AppendRow(table.Row{"Description", cred.Description})
	t.AppendRow(table.Row{"Base URL", cred.BaseURL})
	t.AppendRow(table.Row{"API URL", cred.APIBaseURL})
	t.AppendRow(table.Row{"Type", cred.AuthType})
	t.AppendRow(table.Row{"Endpoint", cred.Endpoint.Name})

	if len(cred.Repositories) > 0 {
		t.AppendRow(table.Row{"", ""})
		for _, repo := range cred.Repositories {
			t.AppendRow(table.Row{"Repositories", repo.String()})
		}
	}

	if len(cred.Organizations) > 0 {
		t.AppendRow(table.Row{"", ""})
		for _, org := range cred.Organizations {
			t.AppendRow(table.Row{"Organizations", org.Name})
		}
	}

	t.SetColumnConfigs([]table.ColumnConfig{
		{Number: 1, AutoMerge: true},
		{Number: 2, AutoMerge: false, WidthMax: 100},
	})
	fmt.Println(t.Render())
}
