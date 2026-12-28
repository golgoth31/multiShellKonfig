/*
Copyright © 2023 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"strings"
	"uuid"

	"github.com/golgoth31/multiShellKonfig/internal/config"
	"github.com/golgoth31/multiShellKonfig/pkg/konfig"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	addCmd = &cobra.Command{
		Use:   "add",
		Short: "Add a new kubeconfig file to the list of known files",
		Long:  ``,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			log.Debug().Msgf("importing file: %s", args[0])

			// read file to ensure it is available

			// make path relative to home dir if possible
			pathOrig := args[0]
			path := ""

			if strings.HasPrefix(pathOrig, homedir) {
				path = strings.TrimPrefix(pathOrig, homedir)
				path = "~" + path
			} else {
				path = pathOrig
			}

			// check if already exists
			add := true
			for _, konfig := range cfgData.Konfigs {
				if path == konfig.Path {
					add = false

					break
				}
			}

			if add {
				if _, err := konfig.Load(path, homedir); err != nil {
					return err
				}

				localConf := config.Konfig{
					Path: path,
					ID:   uuid.New().String(),
				}
				cfgData.Konfigs = append(cfgData.Konfigs, localConf)

				return saveConfig(cfgFile, cfgData)
			}

			log.Info().Msg("path already exists in config")

			return nil
		},
	}
)

func init() {
	rootCmd.AddCommand(addCmd)
}
