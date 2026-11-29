package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"findbooks/internal/config"
	"findbooks/internal/i18n"
	"findbooks/internal/index"
	"findbooks/internal/libman"
	"findbooks/internal/library"
	"findbooks/internal/platform"
	"findbooks/internal/share"
	"findbooks/internal/web"
)

// openURL is replaced in tests.
var openURL = platform.Open

func newWebCmd(a *app) *cobra.Command {
	var (
		port   int
		noOpen bool
		noScan bool
	)
	cmd := &cobra.Command{
		Use:   "web",
		Short: i18n.T(i18n.KeyCmdWebShort),
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) (err error) {
			if port < 0 || port > 65535 {
				return i18n.Errorf(nil, i18n.KeyBadPort, port)
			}
			st, err := a.openStore()
			if err != nil {
				return err
			}
			defer closeStore(st, &err)
			srv, err := web.New(webDeps(st, noScan))
			if err != nil {
				return err
			}
			addr, err := srv.Listen(port)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), i18n.T(i18n.KeyWebRunning, addr))
			if !noOpen {
				if err := openURL(addr); err != nil {
					fmt.Fprintln(cmd.ErrOrStderr(), i18n.T(i18n.KeyWebNoBrowser, err))
				}
			}
			if err := srv.Serve(cmd.Context()); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), i18n.T(i18n.KeyWebStopped))
			return nil
		},
	}
	cmd.Flags().IntVar(&port, "port", 0, i18n.T(i18n.KeyFlagPort))
	cmd.Flags().BoolVar(&noScan, "no-scan", false, i18n.T(i18n.KeyFlagNoScan))
	cmd.Flags().BoolVar(&noOpen, "no-open", false, i18n.T(i18n.KeyFlagNoOpen))
	return cmd
}

func webDeps(st *index.Store, noScan bool) web.Deps {
	settings := func() config.Config {
		c, _ := config.Load() // unreadable settings are the defaults
		return c
	}
	return web.Deps{
		Store: st, Root: library.Root, Open: platform.Open, Reveal: platform.Reveal,
		Scan: libman.Scan, ScanAtStart: !noScan,
		Main:     func() (libman.Main, error) { return libman.OpenMain(st, settings()) },
		PeekMain: func() (string, error) { return libman.PeekMain(settings()) },
		SetMain:  libman.SetMain, ChooseFolder: platform.ChooseFolder, Downloads: platform.DownloadsDir,
		Addresses: share.Addresses, CopyFile: platform.CopyFile,
		ShareDir: func() (string, error) {
			dir, err := platform.DataDir()
			return filepath.Join(dir, "share"), err
		},
		PhoneZip: func() bool { return settings().ZipForPhone() },
		SetPhoneZip: func(on bool) error {
			return config.Update(func(c *config.Config) { c.PhoneZip = &on })
		},
	}
}
