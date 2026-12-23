package main

import (
    "fmt"
    "slices"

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
    supported := map[string]bool{"en": true, "zh": true, "cs": true, "de": true, "es": true, "fr": true, "it": true, "ja": true, "ko": true, "pl": true, "pt": true, "ru": true, "tr": true}

    var all []string
    seen := map[string]bool{}
    for _, b := range language.Supported.BaseLanguages() {
        s := b.String()
        if !seen[s] {
            seen[s] = true
            all = append(all, s)
        }
    }
    for _, s := range []string{"iw", "in", "ji", "jw", "mo", "sh", "chi", "cmn", "fre", "ger", "cze", "wel", "ice", "alb", "arm", "baq", "bur", "geo", "mao", "may", "mac", "scc", "scr", "dut", "gre", "per", "rum", "slo", "tib", "heb", "ind", "yid", "eng", "fil", "no", "nb", "nn"} {
        if !seen[s] {
            seen[s] = true
            all = append(all, s)
        }
    }
    slices.Sort(all)

    fmt.Println("== VALID_BASES")
    // compact list separated by spaces, wrapped
    for i, s := range all {
        fmt.Print(s)
        if i+1 != len(all) {
            fmt.Print(" ")
        }
    }
    fmt.Println()

    fmt.Println("== BASE_MATCH")
    for _, s := range all {
        tag, err := language.Parse(s)
        if err != nil {
            continue
        }
        if supported[s] {
            continue
        }
        t, idx, conf := m.Match(tag)
        if idx == 0 || conf < language.Low {
            continue
        }
        scr, _ := tag.Script()
        reg, _ := tag.Region()
        fmt.Printf("%s %d %s %s %s -> %s\n", s, idx, conf, scr.String(), reg.String(), t.String())
    }
    fmt.Println("== SUPPORTED")
    for _, s := range []string{"zh","cs","de","es","fr","it","ja","ko","pl","pt","ru","tr","en"} {
        tag := language.MustParse(s)
        scr, _ := tag.Script()
        reg, _ := tag.Region()
        fmt.Printf("%s script=%s region=%s\n", s, scr.String(), reg.String())
    }
}
