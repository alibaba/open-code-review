// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"text/tabwriter"

	"github.com/alibaba/open-code-review/internal/llm/pibridge"
	"github.com/spf13/cobra"
)

var piCmd = &cobra.Command{
	Use:   "pi",
	Short: "Manage the optional Pi model backend",
	Long: `Install the optional Pi model backend and manage its credentials.

Pi supplies every provider and model it ships, with API keys, subscription
OAuth, and ambient cloud credentials. Credentials live in Pi's own agent
directory (default ~/.pi/agent). Selecting a Pi provider is explicit:
  ocr config set provider pi:openai
  ocr config set model <model-id>

Install with Node.js >=22.19.0 and npm:
  ocr pi install`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var (
	piJSON          bool
	piLoginAPIKey   bool
	piLoginNoBrowse bool
)

var piInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Install the pinned Pi SDK used by Pi providers",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return pibridge.Install(cmd.Context(), cmd.OutOrStdout())
	},
}

var piProvidersCmd = &cobra.Command{
	Use:   "providers",
	Short: "List providers the installed Pi SDK exposes",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		response, err := pibridge.Call(cmd.Context(), pibridge.Request{Op: pibridge.OpProviders})
		if err != nil {
			return err
		}
		providers := append([]pibridge.Provider(nil), response.Providers...)
		sort.Slice(providers, func(i, j int) bool { return providers[i].ID < providers[j].ID })
		if piJSON {
			if providers == nil {
				providers = []pibridge.Provider{}
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(providers)
		}
		if len(providers) == 0 {
			fmt.Fprintln(cmd.ErrOrStderr(), "The installed Pi SDK exposes no providers.")
			return nil
		}
		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		for _, provider := range providers {
			fmt.Fprintf(w, "%s\t%s\n", provider.ID, provider.Name)
		}
		return w.Flush()
	},
}

var piModelsCmd = &cobra.Command{
	Use:   "models <provider>",
	Short: "List chat models for one Pi provider",
	Args:  exactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _, err := pibridge.ProviderID(pibridge.ProviderPrefix + args[0])
		if err != nil {
			return err
		}
		response, err := pibridge.Call(cmd.Context(), pibridge.Request{Op: pibridge.OpModels, Provider: id})
		if err != nil {
			return err
		}
		models := append([]pibridge.Model(nil), response.Models...)
		sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
		if piJSON {
			if models == nil {
				models = []pibridge.Model{}
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(models)
		}
		if len(models) == 0 {
			fmt.Fprintf(cmd.ErrOrStderr(), "No chat models are available for provider %q. It may only offer non-chat models, or its catalog could not be refreshed.\n", id)
			return nil
		}
		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		for _, model := range models {
			fmt.Fprintf(w, "%s\t%s\n", model.ID, model.Name)
		}
		return w.Flush()
	},
}

var piLoginCmd = &cobra.Command{
	Use:   "login <provider>",
	Short: "Sign in to a Pi provider or save its API key",
	Args:  exactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _, err := pibridge.ProviderID(pibridge.ProviderPrefix + args[0])
		if err != nil {
			return err
		}
		authArgs := []string{"login", id}
		if piLoginAPIKey {
			authArgs = append(authArgs, "--api-key")
		}
		if piLoginNoBrowse {
			authArgs = append(authArgs, "--no-browser")
		}
		return pibridge.Auth(cmd.Context(), authArgs, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
	},
}

var piLogoutCmd = &cobra.Command{
	Use:   "logout <provider>",
	Short: "Remove the stored Pi credential for a provider",
	Args:  exactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _, err := pibridge.ProviderID(pibridge.ProviderPrefix + args[0])
		if err != nil {
			return err
		}
		return pibridge.Auth(cmd.Context(), []string{"logout", id}, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
	},
}

var piStatusCmd = &cobra.Command{
	Use:   "status <provider>",
	Short: "Report whether a provider's credentials are ready",
	Args:  exactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _, err := pibridge.ProviderID(pibridge.ProviderPrefix + args[0])
		if err != nil {
			return err
		}
		authArgs := []string{"check", "--provider", id, "--json", "--no-refresh"}
		return pibridge.Auth(cmd.Context(), authArgs, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
	},
}

func init() {
	piProvidersCmd.Flags().BoolVar(&piJSON, "json", false, "Output provider data as JSON")
	piModelsCmd.Flags().BoolVar(&piJSON, "json", false, "Output model data as JSON")
	piLoginCmd.Flags().BoolVar(&piLoginAPIKey, "api-key", false, "Save an API key instead of signing in with an account")
	piLoginCmd.Flags().BoolVar(&piLoginNoBrowse, "no-browser", false, "Do not open a browser; use another sign-in method, e.g. device code")
	piCmd.AddCommand(piInstallCmd)
	piCmd.AddCommand(piProvidersCmd)
	piCmd.AddCommand(piModelsCmd)
	piCmd.AddCommand(piLoginCmd)
	piCmd.AddCommand(piLogoutCmd)
	piCmd.AddCommand(piStatusCmd)
	rootCmd.AddCommand(piCmd)
}
