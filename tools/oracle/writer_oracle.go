package main

import (
    "fmt"
    "os"
    "path/filepath"
    "strings"

    "github.com/microsoft/TypeScript/tsc/internal/ast"
    "github.com/microsoft/TypeScript/tsc/internal/core"
    "github.com/microsoft/TypeScript/tsc/internal/diagnosticwriter"
    "github.com/microsoft/TypeScript/tsc/internal/diagnostics"
    "github.com/microsoft/TypeScript/tsc/internal/locale"
    "github.com/microsoft/TypeScript/tsc/internal/parser"
    "github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func parseFile(name, text string) *ast.SourceFile {
    fileName := tspath.RootedFilePathFromNormalized(name)
    return parser.ParseSourceFile(ast.SourceFileParseOptions{
        FileName: fileName,
        PathKey:  tspath.CaseSensitive.PathKey(tspath.RootedPath(fileName)),
    }, text, core.ScriptKindTS)
}

func tr(pos, end int) core.TextRange { return core.NewTextRange(pos, end) }

func main() {
    outDir := "/tmp/writer_expected"
    if len(os.Args) > 1 {
        outDir = os.Args[1]
    }
    os.RemoveAll(outDir)
    os.MkdirAll(outDir, 0o755)

    textA := "let alpha = 1;\nlet beta = \"é😀\";  \n\tlet gamma = 3;\r\nlet delta = 4;\n" +
        "line five\nline six\nline seven\nline eight\nline nine\nline ten\n"
    textB := "const x = 1;\n"
    fa := parseFile("/work/a.ts", textA)
    fb := parseFile("/work/sub/b.ts", textB)

    opts := func(loc locale.Locale) *diagnosticwriter.FormattingOptions {
        return &diagnosticwriter.FormattingOptions{
            Locale:           loc,
            CaseSensitivity:  tspath.CaseSensitive,
            CurrentDirectory: tspath.RootedDirectoryPath("/work"),
            NewLine:          "\n",
        }
    }
    plainOpts := &diagnosticwriter.FormattingOptions{NewLine: "\n"}
    de, _ := locale.Parse("de-DE")
    crlfOpts := &diagnosticwriter.FormattingOptions{
        Locale:           de,
        CaseSensitivity:  tspath.CaseSensitive,
        CurrentDirectory: tspath.RootedDirectoryPath("/work"),
        NewLine:          "\r\n",
    }

    save := func(name, text string) {
        os.WriteFile(filepath.Join(outDir, name), []byte(text), 0o644)
        fmt.Printf("%s: %d bytes\n", name, len(text))
    }

    // Plain writer cases.
    {
        d1 := ast.NewDiagnostic(fa, tr(4, 9), diagnostics.Identifier_expected)
        d2 := ast.NewDiagnostic(fa, tr(16, 17), diagnostics.X_0_expected, ")")
        d3 := ast.NewDiagnostic(fb, tr(0, 5), diagnostics.Cannot_find_name_0, "const")
        d3.SetCategory(diagnostics.CategoryWarning)
        ext := ast.NewExternalDiagnostic(fs(fa), tr(0, 3), "mapper", diagnostics.CategorySuggestion, 7, "from mapper")
        var b strings.Builder
        diagnosticwriter.WriteFormatDiagnostics(&b, diagnosticwriter.FromASTDiagnostics([]*ast.Diagnostic{d1, d2, d3, ext}), plainOpts)
        save("plain.txt", b.String())

        var b2 strings.Builder
        diagnosticwriter.WriteFormatDiagnostics(&b2, diagnosticwriter.FromASTDiagnostics([]*ast.Diagnostic{d1, d2, d3}), opts(locale.Default))
        save("plain_rel.txt", b2.String())
    }

    // Pretty writer: single-line code frames, colors, chains, related info.
    {
        parent := ast.NewDiagnostic(fa, tr(4, 5), diagnostics.X_0_expected, "let")
        child1 := ast.NewDiagnostic(fa, tr(0, 3), diagnostics.Did_you_mean_0, "let")
        child1.AddMessageChain(ast.NewDiagnostic(fa, tr(1, 2), diagnostics.Identifier_expected))
        parent.AddMessageChain(child1)
        relWithFile := ast.NewDiagnostic(fa, tr(20, 24), diagnostics.X_0_is_declared_here, "beta")
        relNoFile := ast.NewCompilerDiagnostic(diagnostics.Did_you_forget_to_use_await)
        parent.AddRelatedInfo(relWithFile)
        parent.AddRelatedInfo(relNoFile)

        var b strings.Builder
        diagnosticwriter.FormatDiagnosticWithColorAndContext(&b, diagnosticwriter.WrapASTDiagnostic(parent), opts(locale.Default))
        save("pretty_chain.txt", b.String())

        // Multiple diagnostics: outer newline separators.
        d1 := ast.NewDiagnostic(fa, tr(4, 9), diagnostics.Identifier_expected)
        d2 := ast.NewDiagnostic(fb, tr(6, 7), diagnostics.X_0_expected, "x")
        d2.SetCategory(diagnostics.CategoryWarning)
        var b2 strings.Builder
        diagnosticwriter.FormatDiagnosticsWithColorAndContext(&b2, diagnosticwriter.FromASTDiagnostics([]*ast.Diagnostic{d1, d2}), opts(locale.Default))
        save("pretty_multi.txt", b2.String())
    }

    // Pretty writer: multiline code frames, ellipsis, tabs, CRLF, UTF-16 columns.
    {
        // Zero-length span at emoji line.
        zero := ast.NewDiagnostic(fa, tr(20, 20), diagnostics.Identifier_expected)
        var b strings.Builder
        diagnosticwriter.FormatDiagnosticWithColorAndContext(&b, diagnosticwriter.WrapASTDiagnostic(zero), opts(locale.Default))
        save("pretty_zero_len.txt", b.String())

        // Span across lines 5..10 (six lines) with ellipsis.
        start5 := strings.Index(textA, "line five")
        end10 := strings.Index(textA, "line ten") + len("line ten")
        multi := ast.NewDiagnostic(fa, tr(start5, end10), diagnostics.X_0_expected, "multi")
        var b2 strings.Builder
        diagnosticwriter.FormatDiagnosticWithColorAndContext(&b2, diagnosticwriter.WrapASTDiagnostic(multi), opts(locale.Default))
        save("pretty_multiline.txt", b2.String())

        // Tab line and trailing spaces line.
        tabPos := strings.Index(textA, "\tlet")
        tab := ast.NewDiagnostic(fa, tr(tabPos+1, tabPos+4), diagnostics.Identifier_expected)
        var b3 strings.Builder
        diagnosticwriter.FormatDiagnosticWithColorAndContext(&b3, diagnosticwriter.WrapASTDiagnostic(tab), opts(locale.Default))
        save("pretty_tab.txt", b3.String())

        trailing := ast.NewDiagnostic(fa, tr(33, 36), diagnostics.Identifier_expected)
        var b4 strings.Builder
        diagnosticwriter.FormatDiagnosticWithColorAndContext(&b4, diagnosticwriter.WrapASTDiagnostic(trailing), opts(locale.Default))
        save("pretty_trailing.txt", b4.String())

        // Span starts after emoji and at end of line.
        emojiEnd := strings.Index(textA, "😀") + len("😀")
        emoji := ast.NewDiagnostic(fa, tr(emojiEnd, emojiEnd+2), diagnostics.Identifier_expected)
        var b5 strings.Builder
        diagnosticwriter.FormatDiagnosticWithColorAndContext(&b5, diagnosticwriter.WrapASTDiagnostic(emoji), opts(locale.Default))
        save("pretty_emoji.txt", b5.String())

        // Binary file message skips code frame.
        bin := ast.NewDiagnostic(fa, tr(0, 1), diagnostics.File_appears_to_be_binary)
        var b6 strings.Builder
        diagnosticwriter.FormatDiagnosticWithColorAndContext(&b6, diagnosticwriter.WrapASTDiagnostic(bin), opts(locale.Default))
        save("pretty_binary.txt", b6.String())

        // Locale de and CRLF options.
        deDiag := ast.NewDiagnostic(fa, tr(4, 9), diagnostics.Identifier_expected)
        var b7 strings.Builder
        diagnosticwriter.FormatDiagnosticWithColorAndContext(&b7, diagnosticwriter.WrapASTDiagnostic(deDiag), crlfOpts)
        save("pretty_de_crlf.txt", b7.String())
    }

    // Error summaries.
    {
        d1 := ast.NewDiagnostic(fa, tr(4, 5), diagnostics.Identifier_expected)
        d2 := ast.NewDiagnostic(fa, tr(20, 21), diagnostics.X_0_expected, "b")
        d3 := ast.NewDiagnostic(fb, tr(6, 7), diagnostics.Identifier_expected)
        dWarn := ast.NewDiagnostic(fa, tr(0, 1), diagnostics.Identifier_expected)
        dWarn.SetCategory(diagnostics.CategoryWarning)
        global := ast.NewCompilerDiagnostic(diagnostics.Identifier_expected)

        summarize := func(name string, ds []*ast.Diagnostic, o *diagnosticwriter.FormattingOptions) {
            var b strings.Builder
            diagnosticwriter.WriteErrorSummaryText(&b, diagnosticwriter.FromASTDiagnostics(ds), o)
            save(name, b.String())
        }
        summarize("summary_none.txt", []*ast.Diagnostic{dWarn}, opts(locale.Default))
        summarize("summary_one_global.txt", []*ast.Diagnostic{global}, opts(locale.Default))
        summarize("summary_one_file.txt", []*ast.Diagnostic{d1}, opts(locale.Default))
        summarize("summary_one_file_huge_rel.txt", []*ast.Diagnostic{d1}, opts(locale.Default))
        summarize("summary_two_same.txt", []*ast.Diagnostic{d1, d2, dWarn}, opts(locale.Default))
        summarize("summary_two_files.txt", []*ast.Diagnostic{d1, d2, d3, dWarn}, opts(locale.Default))
        summarize("summary_global_and_file.txt", []*ast.Diagnostic{global, d1}, opts(locale.Default))

        // Many errors for tabular padding and German localization.
        many := []*ast.Diagnostic{}
        for i := 0; i < 12; i++ {
            many = append(many, ast.NewDiagnostic(fa, tr(4+i, 5+i), diagnostics.Identifier_expected))
        }
        for i := 0; i < 3; i++ {
            many = append(many, ast.NewDiagnostic(fb, tr(0, 1), diagnostics.Identifier_expected))
        }
        summarize("summary_many.txt", many, opts(locale.Default))
        summarize("summary_de.txt", []*ast.Diagnostic{d1, d3}, crlfOpts)
        // >9 errors in many groups to exercise headerPadding >0? max 12 digits 2 < "Errors" 6.
    }

    // Status messages.
    {
        d := ast.NewDiagnostic(fa, tr(4, 5), diagnostics.Identifier_expected)
        var b strings.Builder
        diagnosticwriter.FormatDiagnosticsStatusWithColorAndTime(&b, "12:34:56", diagnosticwriter.WrapASTDiagnostic(d), opts(locale.Default))
        save("status_color.txt", b.String())
        var b2 strings.Builder
        diagnosticwriter.FormatDiagnosticsStatusAndTime(&b2, "12:34:56", diagnosticwriter.WrapASTDiagnostic(d), opts(locale.Default))
        save("status_plain.txt", b2.String())
    }
}

func fs(f *ast.SourceFile) *ast.SourceFile { return f }
