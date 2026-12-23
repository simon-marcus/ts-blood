package main

import (
    "fmt"
    "os"
    "slices"
    "strings"

    "golang.org/x/text/language"
)

func main() {
    tags := []language.Tag{
        language.English,
        language.MustParse("zh-CN"), language.MustParse("zh-TW"),
        language.MustParse("cs-CZ"), language.MustParse("de-DE"),
        language.MustParse("es-ES"), language.MustParse("fr-FR"),
        language.MustParse("it-IT"), language.MustParse("ja-JP"),
        language.MustParse("ko-KR"), language.MustParse("pl-PL"),
        language.MustParse("pt-BR"), language.MustParse("ru-RU"),
        language.MustParse("tr-TR"),
    }
    m := language.NewMatcher(tags)
    indexFor := func(s string) int {
        tag, _ := language.Parse(s)
        _, idx, conf := m.Match(tag)
        if conf < language.Low || idx <= 0 || idx >= len(tags) {
            return 0
        }
        return idx
    }
    seen := map[string]bool{}
    var cases []string
    add := func(s string) {
        if !seen[s] {
            seen[s] = true
            cases = append(cases, s)
        }
    }
    for _, b := range language.Supported.BaseLanguages() {
        add(b.String())
    }
    for _, b := range []string{"iw", "in", "ji", "jw", "mo", "sh", "chi", "cmn", "fre", "ger", "cze", "wel", "ice", "alb", "arm", "baq", "bur", "geo", "mao", "may", "mac", "scc", "scr", "dut", "gre", "per", "rum", "slo", "tib", "root", "und"} {
        add(b)
    }
    bases := []string{"ab", "ay", "az", "be", "br", "co", "crs", "eu", "gl", "gn", "gsw", "ht", "hy", "kg", "kk", "ku", "ky", "la", "lb", "ln", "lua", "mg", "mn", "oc", "qu", "rm", "rw", "tg", "tk", "tt", "uz", "wo", "zh", "cmn", "ug", "ru", "de", "fr", "es", "it", "pt", "cs", "pl", "tr", "ja", "ko", "en", "sr", "uk", "af", "fil", "yue", "nan", "gan"}
    suffixes := []string{"-Latn", "-Cyrl", "-Hans", "-Hant", "-Jpan", "-Kore", "-Arab", "-Armn", "-US", "-GB", "-DE", "-AT", "-CH", "-FR", "-CA", "-ES", "-MX", "-PT", "-BR", "-AO", "-CN", "-SG", "-TW", "-HK", "-MO", "-JP", "-KR", "-TR", "-CY", "-RU", "-BY", "-KZ", "-CZ", "-PL", "-419", "-1901", "-u-co-phonebk", "-x-private"}
    for _, b := range bases {
        for _, suf := range suffixes {
            add(b + suf)
        }
    }
    for _, s := range []string{
        "", "C", "POSIX", "invalid_locale", "123", "de--DE", "de-DE-", "-de", "zz", "xx-YY", "zzz", "xyz", "abcd", "q", "und-DE", "und-FR", "und-ES", "und-IT", "und-PT", "und-BR", "und-JP", "und-KR", "und-TR", "und-RU", "und-CN", "und-TW", "und-HK", "und-CZ", "und-PL", "und-Cyrl", "und-Hans", "und-Hant", "und-Latn", "und-Arab", "root", "de_DE", "EN-us", "ZH-cn", "DE-DE", "zh-Hans-CN", "zh-Hant-TW", "zh-Hans-TW", "zh-Hant-CN", "zh-Hant-HK", "zh-Hans-HK", "zh-Hant-SG", "zh-Hans-SG", "zh-HK", "zh-MO", "zh-SG", "pt-PT", "pt-AO", "cs-SK", "fr-CH", "de-LU", "es-419", "az-Cyrl", "az-Latn", "kk-Latn", "kk-Cyrl", "hy-Latn", "hy-Cyrl", "ru-Latn", "br-Cyrl", "ku-Arab", "de-Abcd", "en-ZY", "de-ZY", "en-Zzzz", "en-US-posix", "i-klingon", "no", "nb", "nn", "tl", "sh", "sr", "sr-Cyrl", "sr-Latn", "uk", "uk-UA", "zh-yue", "yue-Hant", "yue-Hans", "nan-Hant-TW", "ug-Hans", "ug-Hant", "ug-Arab",
    } {
        add(s)
    }
    slices.Sort(cases)
    out := os.Stdout
    for _, s := range cases {
        if s == "" {
            continue
        }
        if strings.ContainsAny(s, "\t\n\r") {
            continue
        }
        fmt.Fprintf(out, "%s\t%d\n", s, indexFor(s))
    }
}
