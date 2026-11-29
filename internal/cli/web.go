package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"findbooks/internal/i18n"
	"findbooks/internal/library"
	"findbooks/internal/platform"
	"findbooks/internal/web"
)

// openURL is replaced in tests.
var openURL = platform.Open

func newWebCmd(a *app) *cobra.Command {
	var (
		port   int
		noOpen bool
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
			srv, err := web.New(web.Deps{Store: st, Root: library.Root, Open: platform.Open, Reveal: platform.Reveal})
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
	cmd.Flags().BoolVar(&noOpen, "no-open", false, i18n.T(i18n.KeyFlagNoOpen))
	return cmd
}
