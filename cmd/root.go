/*
Copyright © 2023 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/golgoth31/multiShellKonfig/internal/config"
	"github.com/golgoth31/multiShellKonfig/internal/securefs"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var rootCmd = &cobra.Command{
	Use:   "msk",
	Short: "A brief description of your application",
	PersistentPreRun: func(cmd *cobra.Command, _ []string) {
		// Flags and arguments are valid here: later errors are not about usage.
		cmd.SilenceUsage = true
	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)
	// initConfig()

	rootCmd.PersistentFlags().BoolVarP(&debug, "debug", "d", false, "debug mode")
	rootCmd.PersistentFlags().BoolVar(&noID, "no-id", false, "disable request id usage")
}

// initConfig reads in config file and ENV variables if set.
func initConfig() {
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	if debug {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	}
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})

	var err error
	homedir, err = os.UserHomeDir()
	cobra.CheckErr(err)

	cfgDir = filepath.Join(homedir, ".kube", "msk")
	cfgFile = filepath.Join(cfgDir, "config.yaml")
	cfgContextsPath = filepath.Join(cfgDir, "contexts")

	cfgData, err = loadConfig(cfgFile, cfgContextsPath, os.ReadFile)
	cobra.CheckErr(err)
}

func loadConfig(cfgFile, contextsPath string, readFile func(string) ([]byte, error)) (config.Konfigs, error) {
	if err := securefs.EnsureDir(filepath.Dir(cfgFile), "."); err != nil {
		return config.Konfigs{}, err
	}
	if err := securefs.EnsureDir(filepath.Dir(contextsPath), filepath.Base(contextsPath)); err != nil {
		return config.Konfigs{}, err
	}
	data, err := readFile(cfgFile)
	if errors.Is(err, fs.ErrNotExist) {
		return config.DefaultConfig, saveConfig(cfgFile, config.DefaultConfig)
	}
	if err != nil {
		return config.Konfigs{}, err
	}
	var result config.Konfigs
	if err := yaml.Unmarshal(data, &result); err != nil {
		return config.Konfigs{}, err
	}
	return result, nil
}

func saveConfig(cfgFile string, data config.Konfigs) error {
	encoded, err := yaml.Marshal(data)
	if err != nil {
		return err
	}
	return securefs.WriteFileAtomic(filepath.Dir(cfgFile), filepath.Base(cfgFile), encoded, filePerm)
}
