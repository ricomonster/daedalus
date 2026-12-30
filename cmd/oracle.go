/*
Copyright © 2026 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"fmt"

	"github.com/ricomonster/daedalus/config"
	"github.com/ricomonster/daedalus/oracle"
	"github.com/spf13/cobra"
)

var oracleCmd = &cobra.Command{
	Use:   "oracle",
	Short: "Configure the LLM providers that answer prompts.",
}

var oracleSetCmd = &cobra.Command{
	Use:   "set",
	Short: "Set oracle configuration.",
}

var oracleSetDefaultCmd = &cobra.Command{
	Use:   "default <provider>",
	Short: "Set the provider that oracle tries first.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conf, err := config.New()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		provider := oracle.Provider(args[0])
		if err := oracle.New(conf).SetDefaultProvider(cmd.Context(), provider); err != nil {
			return err
		}

		cmd.Printf("Default provider set to %s\n", provider)
		return nil
	},
}

var oracleSetKeyCmd = &cobra.Command{
	Use:   "key <provider> <value>",
	Short: "Set the API key of a provider.",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		conf, err := config.New()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		provider := oracle.Provider(args[0])
		if err := oracle.New(conf).SetKey(cmd.Context(), provider, args[1]); err != nil {
			return err
		}

		cmd.Printf("API key set for %s\n", provider)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(oracleCmd)
	oracleCmd.AddCommand(oracleSetCmd)
	oracleSetCmd.AddCommand(oracleSetDefaultCmd, oracleSetKeyCmd)
}
