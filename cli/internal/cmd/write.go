package cmd

import (
	"context"
	"io"
	"os"

	"github.com/spf13/cobra"

	"chainee.org/chainee/cli/internal/platform"
	"chainee.org/chainee/cli/internal/render"
	"chainee.org/chainee/cli/internal/resource"
)

type writeOptions struct {
	kubeconfig string
	namespace  string
	files      []string
	format     string
	quiet      bool
}

func newApplyCmd() *cobra.Command {
	o := &writeOptions{}
	c := &cobra.Command{
		Use:   "apply",
		Short: "Create or update platform objects from files",
		Long: `Create or update platform objects declared in YAML documents.

Reads one or more files, or stdin with "-". A document without a namespace takes
the one given with --namespace.`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return runWrite(c, o, true) },
	}
	bindWriteFlags(c, o)
	c.MarkFlagRequired("file")
	return c
}

func newDeleteCmd() *cobra.Command {
	o := &writeOptions{}
	c := &cobra.Command{
		Use:   "delete",
		Short: "Delete platform objects declared in files",
		Long:  `Delete the platform objects declared in YAML documents, from files or stdin with "-".`,
		Args:  cobra.NoArgs,
		RunE:  func(c *cobra.Command, _ []string) error { return runWrite(c, o, false) },
	}
	bindWriteFlags(c, o)
	c.MarkFlagRequired("file")
	return c
}

func bindWriteFlags(c *cobra.Command, o *writeOptions) {
	c.Flags().StringVar(&o.kubeconfig, "kubeconfig", "", "path to kubeconfig")
	c.Flags().StringArrayVarP(&o.files, "file", "f", nil, "file with objects ('-' for stdin, repeatable)")
	c.Flags().StringVarP(&o.namespace, "namespace", "n", "", "namespace applied to documents without one")
	c.Flags().StringVarP(&o.format, "format", "o", "table", "output format: table, json or yaml")
	c.Flags().BoolVarP(&o.quiet, "quiet", "q", false, "print nothing")
}

func runWrite(c *cobra.Command, o *writeOptions, apply bool) error {
	pc, err := platform.New(o.kubeconfig)
	if err != nil {
		return err
	}
	ctx := context.Background()
	var results []resource.Result
	for _, path := range o.files {
		reader, closeFn, err := openFile(path)
		if err != nil {
			return err
		}
		var batch []resource.Result
		if apply {
			batch, err = resource.Applier{Client: pc, Namespace: o.namespace}.Apply(ctx, reader)
		} else {
			batch, err = resource.Deleter{Client: pc, Namespace: o.namespace}.Delete(ctx, reader)
		}
		closeFn()
		if err != nil {
			return err
		}
		results = append(results, batch...)
	}
	return render.Results{Format: o.format, Quiet: o.quiet}.Render(c.OutOrStdout(), results)
}

func openFile(path string) (io.Reader, func(), error) {
	if path == "-" {
		return os.Stdin, func() {}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, func() {}, err
	}
	return f, func() { f.Close() }, nil
}
