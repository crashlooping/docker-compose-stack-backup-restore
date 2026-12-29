package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/crashlooping/docker-compose-stack-backup-restore/internal/backup"
	"github.com/goccy/go-yaml"
)

// Release builds can override the module version with -ldflags "-X main.version=...".
var version string

func buildVersion(override string, info *debug.BuildInfo) string {
	if override != "" {
		return override
	}
	if info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "version") {
		info, _ := debug.ReadBuildInfo()
		fmt.Println("dcsbr", buildVersion(version, info))
		return
	}

	if len(os.Args) == 1 || os.Args[1] == "--help" || os.Args[1] == "-h" {
		fmt.Println(`docker-compose-stack-backup-restore

Usage:
  dcsbr.exe backup [<source>] [--yes]
    Run backup for all stacks defined in config.yaml, or only the specified source if provided and present in the sources list.
    --yes, -y   Skip the confirmation prompt (for cron/automated backups).

  dcsbr.exe restore --target <restore-folder> <backup-archive>
    Restore a backup archive (.tar.gz, .zip, .tar.zst, or .enc) to the target folder.

  dcsbr.exe decrypt --target <target-folder> <backup-archive.enc>
    Decrypt an encrypted backup file to the target folder (no extraction).

  dcsbr.exe verify
    Print and verify the config.yaml file, masking the password field.

Options:
  --version    Show the build version (also: dcsbr.exe version).
  --help, -h   Show this help message.

Supported formats: tar.gz, zip, zst (Zstandard multithreaded compression)
See README.md for more details and configuration examples.`)
		return
	}

	if os.Args[1] == "backup" {
		startTime := time.Now()
		backupCmd := flag.NewFlagSet("backup", flag.ExitOnError)
		var yesFlag bool
		backupCmd.BoolVar(&yesFlag, "yes", false, "Skip confirmation prompt (for cron/automated backups)")
		backupCmd.BoolVar(&yesFlag, "y", false, "Skip confirmation prompt (for cron/automated backups)")
		backupCmd.Parse(os.Args[2:])
		cfg, err := backup.LoadConfig("config.yaml")
		if err != nil {
			fmt.Println("Error loading config.yaml:", err)
			os.Exit(1)
		}
		// Sudo-required logic: abort if sudo is required and not running as root on Linux
		if cfg.Backup.SudoRequired {
			if runtime.GOOS == "linux" && os.Geteuid() != 0 {
				fmt.Fprintln(os.Stderr, "Error: This backup requires sudo/root privileges. Please run the tool with sudo.")
				os.Exit(1)
			}
		}
		// Support: dcsbr backup [<source>]
		sources := cfg.Backup.Sources
		if backupCmd.NArg() > 0 {
			sourceArg := backupCmd.Arg(0)
			found := false
			for _, srcPath := range cfg.Backup.Sources {
				if srcPath == sourceArg {
					sources = []string{srcPath}
					found = true
					break
				}
			}
			if !found {
				fmt.Fprintf(os.Stderr, "Error: source '%s' not found in config.yaml sources list.\n", sourceArg)
				os.Exit(1)
			}
		}
		if backupCmd.NArg() > 0 {
			// Single-source backup: back up just that source, restarting as usual.
			for _, srcPath := range sources {
				absSrc, _ := filepath.Abs(srcPath)
				absDst, _ := filepath.Abs(cfg.Backup.Target)
				fmt.Printf("Starting backup of '%s' to '%s' (formats: %v)...\n", absSrc, absDst, cfg.Backup.Formats)
				if cfg.Backup.Password != "" {
					fmt.Println("[encryption] Password is set. Encrypted backups will be created.")
				} else {
					fmt.Println("[encryption] No password set. Backups will NOT be encrypted.")
				}
				err := backup.BackupComposeStackWithFormats(absSrc, absDst, cfg.Backup.Formats, cfg.Backup.Password, cfg.Backup.MaxBackups, cfg.Backup.Prefix)
				if err != nil {
					fmt.Printf("Error backing up %s: %v\n", absSrc, err)
				}
			}
		} else {
			// Full backup: honor sources_first_last ordering (monitoring tools
			// stop first and restart last).
			printBackupPlan(cfg)
			if !yesFlag {
				fmt.Print("\nAre you sure you want to proceed? (y/N): ")
				var confirm string
				fmt.Scanln(&confirm)
				if confirm != "y" && confirm != "Y" {
					fmt.Println("Backup cancelled.")
					os.Exit(0)
				}
			}
			if err := backup.BackupAllSources(cfg); err != nil {
				fmt.Printf("Error during backup: %v\n", err)
			}
		}
		fmt.Printf("All backups completed in %s.\n", time.Since(startTime).Round(time.Millisecond))
		return
	} else if len(os.Args) > 1 && os.Args[1] == "restore" {
		restoreStart := time.Now()
		restoreCmd := flag.NewFlagSet("restore", flag.ExitOnError)
		target := restoreCmd.String("target", ".", "Target directory for stack restore")
		restoreCmd.Parse(os.Args[2:])
		if restoreCmd.NArg() < 1 {
			fmt.Println("Usage: dcsbr restore [--target DIR] <backup-archive>")
			os.Exit(1)
		}
		cfg, err := backup.LoadConfig("config.yaml")
		if err != nil {
			fmt.Println("Error loading config.yaml:", err)
			os.Exit(1)
		}
		archivePath := restoreCmd.Arg(0)
		stackName := extractStackNameFromArchive(archivePath, cfg.Backup.Prefix)
		resolvedTarget := filepath.Join(*target, stackName)
		if err := os.MkdirAll(resolvedTarget, 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating target folder: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("\nRestore will extract from:\n  Source archive: %s\n  Target folder:  %s\n", archivePath, resolvedTarget)
		fmt.Print("\nAre you sure you want to proceed? (y/N): ")
		var confirm string
		fmt.Scanln(&confirm)
		if confirm != "y" && confirm != "Y" {
			fmt.Println("Restore cancelled.")
			os.Exit(0)
		}
		opts := backup.RestoreOptions{TargetDir: resolvedTarget}
		// If encrypted, pass password from config if present (reuse already loaded cfg)
		if strings.HasSuffix(archivePath, ".enc") {
			if cfg.Backup.Password != "" {
				opts.Password = cfg.Backup.Password
			}
		}
		if err := backup.RestoreFromBackup(archivePath, opts); err != nil {
			fmt.Fprintf(os.Stderr, "Restore failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Restore completed successfully in %s.\n", time.Since(restoreStart).Round(time.Millisecond))
		return
	} else if len(os.Args) > 1 && os.Args[1] == "decrypt" {
		decryptCmd := flag.NewFlagSet("decrypt", flag.ExitOnError)
		target := decryptCmd.String("target", ".", "Target directory for decrypted file")
		decryptCmd.Parse(os.Args[2:])
		if decryptCmd.NArg() < 1 {
			fmt.Println("Usage: dcsbr decrypt --target DIR <backup-archive.enc>")
			os.Exit(1)
		}
		cfg, err := backup.LoadConfig("config.yaml")
		if err != nil {
			fmt.Println("Error loading config.yaml:", err)
			os.Exit(1)
		}
		encPath := decryptCmd.Arg(0)
		password := ""
		if cfg != nil && cfg.Backup.Password != "" {
			password = cfg.Backup.Password
		} else {
			fmt.Print("Enter password to decrypt backup: ")
			var pw string
			fmt.Scanln(&pw)
			password = strings.TrimSpace(pw)
		}
		outName := filepath.Base(encPath[:len(encPath)-4])
		if strings.HasPrefix(outName, cfg.Backup.Prefix+"_backup_") {
			outName = outName[len(cfg.Backup.Prefix+"_backup_"):]
		}
		outPath := filepath.Join(*target, cfg.Backup.Prefix+"_backup_"+outName)
		err = backup.DecryptBackupFile(encPath, outPath, password)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Decryption failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Decryption completed successfully.")
		return
	} else if len(os.Args) > 1 && (os.Args[1] == "verify" || os.Args[1] == "--verify") {
		cfg, err := backup.LoadConfig("config.yaml")
		if err != nil {
			fmt.Println("Error loading config.yaml:", err)
			os.Exit(1)
		}
		// Mask the password
		maskedCfg := *cfg
		if maskedCfg.Backup.Password != "" {
			maskedCfg.Backup.Password = strings.Repeat("*", len(maskedCfg.Backup.Password))
		}
		out, err := yaml.Marshal(&maskedCfg)
		if err != nil {
			fmt.Println("Error marshaling config:", err)
			os.Exit(1)
		}
		fmt.Println("Config loaded and verified:")
		fmt.Println(string(out))
		fmt.Println("Config verification successful.")
		return
	}
}

// printBackupPlan shows the order in which sources will be backed up before
// asking for confirmation. sources_first_last are stopped and backed up first,
// then every regular source, and finally the first/last sources are restarted.
func printBackupPlan(cfg *backup.Config) {
	fmt.Println("\nBackup plan (in order):")
	step := 1
	for _, srcPath := range cfg.Backup.SourcesFirstLast {
		fmt.Printf("  %d. %s (stop + backup first, restart last)\n", step, srcPath)
		step++
	}
	for _, srcPath := range cfg.Backup.Sources {
		fmt.Printf("  %d. %s\n", step, srcPath)
		step++
	}
	if len(cfg.Backup.SourcesFirstLast) > 0 {
		fmt.Println("  Then restart the sources_first_last stacks.")
	}
	fmt.Printf("Target: %s | Formats: %v\n", cfg.Backup.Target, cfg.Backup.Formats)
}

func extractStackNameFromArchive(archivePath string, prefix string) string {
	base := filepath.Base(archivePath)
	// Strip .enc suffix first to handle encrypted archives
	name := base
	if strings.HasSuffix(name, ".enc") {
		name = name[:len(name)-4]
	}
	re := regexp.MustCompile(fmt.Sprintf(`^%s_backup_(.+?)_\d{8}_\d{6}\.(tar\.gz|zip|tar\.zst)$`, regexp.QuoteMeta(prefix)))
	matches := re.FindStringSubmatch(name)
	if len(matches) > 1 {
		return matches[1]
	}
	// fallback: remove extension and prefix_backup_ prefix
	if strings.HasPrefix(name, prefix+"_backup_") {
		name = name[len(prefix+"_backup_"):]
	}
	if idx := strings.Index(name, "_"); idx > 0 {
		name = name[:idx]
	}
	return name
}
