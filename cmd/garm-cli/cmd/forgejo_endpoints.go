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

	"github.com/spf13/cobra"

	apiClientEndpoints "github.com/cloudbase/garm/client/endpoints"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/util/appdefaults"
)

var (
	forgejoToolsMetadataURL    string
	forgejoUseInternalMetadata bool
)

var forgejoEndpointCmd = &cobra.Command{
	Use:          "endpoint",
	SilenceUsage: true,
	Short:        "Manage Forgejo endpoints",
	Long: `Manage Forgejo endpoints.

This command allows you to configure and manage Forgejo endpoints`,
	Run: nil,
}

var forgejoEndpointListCmd = &cobra.Command{
	Use:          "list",
	Aliases:      []string{"ls"},
	SilenceUsage: true,
	Short:        "List Forgejo endpoints",
	Long:         `List all configured Forgejo endpoints.`,
	RunE: func(_ *cobra.Command, _ []string) error {
		if needsInit {
			return errNeedsInitError
		}

		newListReq := apiClientEndpoints.NewListForgejoEndpointsParams()
		response, err := apiCli.Endpoints.ListForgejoEndpoints(newListReq, authToken)
		if err != nil {
			return err
		}
		formatEndpoints(response.Payload)
		return nil
	},
}

var forgejoEndpointShowCmd = &cobra.Command{
	Use:          "show",
	Aliases:      []string{"get"},
	SilenceUsage: true,
	Short:        "Show Forgejo endpoint",
	Long:         `Show details of a Forgejo endpoint.`,
	RunE: func(_ *cobra.Command, args []string) error {
		if needsInit {
			return errNeedsInitError
		}
		if len(args) == 0 {
			return fmt.Errorf("requires an endpoint name")
		}
		if len(args) > 1 {
			return fmt.Errorf("too many arguments")
		}

		newShowReq := apiClientEndpoints.NewGetForgejoEndpointParams()
		newShowReq.Name = args[0]
		response, err := apiCli.Endpoints.GetForgejoEndpoint(newShowReq, authToken)
		if err != nil {
			return err
		}
		formatOneEndpoint(response.Payload)
		return nil
	},
}

var forgejoEndpointCreateCmd = &cobra.Command{
	Use:          "create",
	SilenceUsage: true,
	Short:        "Create Forgejo endpoint",
	Long:         `Create a new Forgejo endpoint.`,
	RunE: func(_ *cobra.Command, _ []string) error {
		if needsInit {
			return errNeedsInitError
		}

		createParams, err := parseForgejoCreateParams()
		if err != nil {
			return err
		}

		newCreateReq := apiClientEndpoints.NewCreateForgejoEndpointParams()
		newCreateReq.Body = createParams

		response, err := apiCli.Endpoints.CreateForgejoEndpoint(newCreateReq, authToken)
		if err != nil {
			return err
		}
		formatOneEndpoint(response.Payload)
		return nil
	},
}

var forgejoEndpointDeleteCmd = &cobra.Command{
	Use:          "delete",
	Aliases:      []string{"remove", "rm"},
	SilenceUsage: true,
	Short:        "Delete Forgejo endpoint",
	Long:         "Delete a Forgejo endpoint",
	RunE: func(_ *cobra.Command, args []string) error {
		if needsInit {
			return errNeedsInitError
		}
		if len(args) == 0 {
			return fmt.Errorf("requires an endpoint name")
		}
		if len(args) > 1 {
			return fmt.Errorf("too many arguments")
		}

		newDeleteReq := apiClientEndpoints.NewDeleteForgejoEndpointParams()
		newDeleteReq.Name = args[0]
		if err := apiCli.Endpoints.DeleteForgejoEndpoint(newDeleteReq, authToken); err != nil {
			return err
		}
		return nil
	},
}

var forgejoEndpointUpdateCmd = &cobra.Command{
	Use:          "update",
	Short:        "Update Forgejo endpoint",
	Long:         "Update a Forgejo endpoint",
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if needsInit {
			return errNeedsInitError
		}
		if len(args) == 0 {
			return fmt.Errorf("requires an endpoint name")
		}
		if len(args) > 1 {
			return fmt.Errorf("too many arguments")
		}

		updateParams := params.UpdateForgejoEndpointParams{}
		var hasChanges bool
		if cmd.Flags().Changed("ca-cert-path") {
			cert, err := parseAndReadCABundle(endpointCACertPath)
			if err != nil {
				return err
			}
			updateParams.CACertBundle = cert
			hasChanges = true
		}

		if cmd.Flags().Changed("tools-metadata-url") {
			updateParams.ToolsMetadataURL = forgejoToolsMetadataURL
			hasChanges = true
		}

		if cmd.Flags().Changed("use-internal-tools-metadata") {
			updateParams.UseInternalToolsMetadata = &forgejoUseInternalMetadata
			hasChanges = true
		}

		if cmd.Flags().Changed("description") {
			updateParams.Description = &endpointDescription
			hasChanges = true
		}

		if cmd.Flags().Changed("base-url") {
			updateParams.BaseURL = &endpointBaseURL
			hasChanges = true
		}

		if cmd.Flags().Changed("api-base-url") {
			updateParams.APIBaseURL = &endpointAPIBaseURL
			hasChanges = true
		}
		if !hasChanges {
			fmt.Println("no changes made")
			return nil
		}

		newEndpointUpdateReq := apiClientEndpoints.NewUpdateForgejoEndpointParams()
		newEndpointUpdateReq.Name = args[0]
		newEndpointUpdateReq.Body = updateParams

		response, err := apiCli.Endpoints.UpdateForgejoEndpoint(newEndpointUpdateReq, authToken)
		if err != nil {
			return err
		}
		formatOneEndpoint(response.Payload)
		return nil
	},
}

func init() {
	forgejoEndpointCreateCmd.Flags().StringVar(&endpointName, "name", "", "Name of the Forgejo endpoint")
	forgejoEndpointCreateCmd.Flags().StringVar(&endpointDescription, "description", "", "Description for the github endpoint")
	forgejoEndpointCreateCmd.Flags().StringVar(&endpointBaseURL, "base-url", "", "Base URL of the Forgejo endpoint")
	forgejoEndpointCreateCmd.Flags().StringVar(&endpointAPIBaseURL, "api-base-url", "", "API Base URL of the Forgejo endpoint")
	forgejoEndpointCreateCmd.Flags().StringVar(&endpointCACertPath, "ca-cert-path", "", "CA Cert Path of the Forgejo endpoint")
	forgejoEndpointCreateCmd.Flags().StringVar(&forgejoToolsMetadataURL, "tools-metadata-url", appdefaults.ForgejoRunnerReleasesURL, "URL to the forgejo-runner releases API endpoint.")
	forgejoEndpointCreateCmd.Flags().BoolVar(&forgejoUseInternalMetadata, "use-internal-tools-metadata", false, "Use the static tools information (nightly) and do not attempt to fetch from metadata URL.")

	forgejoEndpointListCmd.Flags().BoolVarP(&long, "long", "l", false, "Include additional info.")

	forgejoEndpointCreateCmd.MarkFlagRequired("name")
	forgejoEndpointCreateCmd.MarkFlagRequired("base-url")
	forgejoEndpointCreateCmd.MarkFlagRequired("api-base-url")

	forgejoEndpointUpdateCmd.Flags().StringVar(&endpointDescription, "description", "", "Description for the forgejo endpoint")
	forgejoEndpointUpdateCmd.Flags().StringVar(&endpointBaseURL, "base-url", "", "Base URL of the Forgejo endpoint")
	forgejoEndpointUpdateCmd.Flags().StringVar(&endpointAPIBaseURL, "api-base-url", "", "API Base URL of the Forgejo endpoint")
	forgejoEndpointUpdateCmd.Flags().StringVar(&endpointCACertPath, "ca-cert-path", "", "CA Cert Path of the Forgejo endpoint")
	forgejoEndpointUpdateCmd.Flags().StringVar(&forgejoToolsMetadataURL, "tools-metadata-url", appdefaults.ForgejoRunnerReleasesURL, "URL to the forgejo-runner releases API endpoint.")
	forgejoEndpointUpdateCmd.Flags().BoolVar(&forgejoUseInternalMetadata, "use-internal-tools-metadata", false, "Use the static tools information (nightly) and do not attempt to fetch from metadata URL.")

	forgejoEndpointCmd.AddCommand(
		forgejoEndpointListCmd,
		forgejoEndpointShowCmd,
		forgejoEndpointCreateCmd,
		forgejoEndpointDeleteCmd,
		forgejoEndpointUpdateCmd,
	)

	forgejoCmd.AddCommand(forgejoEndpointCmd)
}

func parseForgejoCreateParams() (params.CreateForgejoEndpointParams, error) {
	certBundleBytes, err := parseAndReadCABundle(endpointCACertPath)
	if err != nil {
		return params.CreateForgejoEndpointParams{}, err
	}

	ret := params.CreateForgejoEndpointParams{
		Name:                     endpointName,
		BaseURL:                  endpointBaseURL,
		APIBaseURL:               endpointAPIBaseURL,
		Description:              endpointDescription,
		CACertBundle:             certBundleBytes,
		ToolsMetadataURL:         forgejoToolsMetadataURL,
		UseInternalToolsMetadata: &forgejoUseInternalMetadata,
	}
	return ret, nil
}
