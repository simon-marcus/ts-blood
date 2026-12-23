package main

import (
	"fmt"
	"strconv"

	"github.com/microsoft/TypeScript/tsc/internal/semver"
)

func checkSemver() {
	versions := []string{
		"0.0.0", "0.0.0-0", "0.0.0-alpha", "0.0.1", "0.1.0", "0.1.2", "0.1.9", "0.2.0",
		"1.0.0-0", "1.0.0-1", "1.0.0-2", "1.0.0-10", "1.0.0-a", "1.0.0-A", "1.0.0-alpha",
		"1.0.0-alpha.0", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-pre", "1.0.0", "1.0.0+build",
		"1.0.0+build.2", "1.0.1-0", "1.0.1", "1.1.0-0", "1.1.0", "1.2.0", "1.2.3-pre", "1.2.3",
		"1.2.9", "1.9.0", "2.0.0-0", "2.0.0", "2.1.0", "3.0.0", "3.6.0", "3.8.0-0", "3.8.0",
		"4.8.0", "4.9.0-beta", "4.9.0", "10.20.30-rc.1+sha.abc",
	}
	ranges := []string{
		"", "*", "*.*", "*.*.*", "x", "X.x.*", "1", "1.*", "1.x.x", "1.2", "1.2.*", "1.2.3",
		"1.2.3-pre", "=*", "=1", "=1.0", "=1.1.0", ">*", ">1", ">1.0", ">1.1.0", ">4.8",
		">=*", ">=1", ">=1.0", ">=1.1.0", ">=4.9", "<*", "<1", "<1.0", "<1.1.0", "<3.8.0-0", "<4.9",
		"<=*", "<=1", "<=1.0", "<=1.1.0", "<=3.8.0-0", "<=4.8",
		">1.0.0 <2.0.0", ">1 >2", ">1.0.0 || <1.0.0", ">=1.0.0 <2.0.0 || >=3.0.0 <4.0.0",
		"1.0.0 - 2.0.0", "1.0 - 2.1", "1 - 2", "* - 2.0.0", "1.0.0 - *",
		"~0", "~0.1", "~0.1.2", "~1", "~1.2", "~1.2.3",
		"^0", "^0.1", "^0.1.2", "^1", "^1.2", "^1.2.3",
	}

	versions = append(versions, "0", "1", "1.2", "1.2.3-4294967296", "1.2.3-4294967297", "1.2.3-900000000000000000", "1.2.3-9999999999999999999", "1.2.3-K", "1.2.3+aſ", "4294967295.0.0", "0.4294967295.4294967295")
	invalid := []string{"", "1.", "01", "1.02", "1.2.03", "1.2.3-", "1.2.3+", "1.2.3-01", "1.2.3-1a", "1.2.3-a..b", "1.2.3+.", "1.2.3-Σ", "1.2.3+foo_bar", "1.2.3.4", " 1", "v1.0.0", "4294967296", "1.4294967296", "0.0.4294967296", "18446744073709551616", "4294967296.bad", "4294967296.1.1-01"}
	for _, op := range []string{"", "=", ">", ">=", "<", "<=", "~", "^"} {
		for _, v := range append(append([]string{}, versions...), invalid...) {
			ranges = append(ranges, op+v)
		}
		for _, v := range []string{"*", "X", "0.x.1", "x.1.2", "1.2.x-pre+fix", "4294967295", "0.4294967295", "1.x.4294967296"} {
			ranges = append(ranges, op+v)
		}
	}
	for _, space := range []string{" ", "\r\n", "\t", "\v", "\u0085", "\u00a0", "\u2028", "\u2029", "\ufeff"} {
		ranges = append(ranges, space+"1"+space, "1"+space+"-"+space+"2", ">=1"+space+"<2", "1"+space+"||"+space+"2")
	}
	ranges = append(ranges, "||", "1 ||", "1 || || 2", "* || 1", "foo || *", "~>1", ">= 1", "1.2.3-K - 2.0.0+ſ")
	var data corpus
	data.word(uint64(len(versions) + len(invalid)))
	for _, s := range append(versions, invalid...) {
		data.str(s)
	}
	for _, s := range ranges {
		data.str(s)
	}
	run("semver", data, func(o *output) {
		var vs []semver.Version
		for _, s := range append(versions, invalid...) {
			v, err := semver.TryParseVersion(s)
			ctx := func() string { return strconv.Quote(s) }
			got := o.word()
			compare("semver/parse", got, flag(err == nil), ctx)
			desc := o.str()
			if got == 0 {
				component := ""
				if num, ok := err.(*strconv.NumError); ok {
					component = num.Num
				}
				compare("semver/overflow", o.str(), component, ctx)
			}
			if err != nil {
				compare("semver/error-input", desc, s, ctx)
			} else {
				compare("semver/string", desc, v.String(), ctx)
			}
			if got == 1 {
				vs = append(vs, v)
			}
		}
		for i := range vs {
			for j := range vs {
				compare("semver/compare", o.word(), uint64(vs[i].Compare(&vs[j])+1), func() string { return fmt.Sprintf("%s vs %s", vs[i].String(), vs[j].String()) })
			}
		}
		for _, s := range ranges {
			vr, ok := semver.TryParseVersionRange(s)
			ctx := func() string { return strconv.Quote(s) }
			got := o.word()
			compare("range/parse", got, flag(ok), ctx)
			if got == 1 {
				compare("range/string", o.str(), vr.String(), ctx)
				for j := range vs {
					compare("range/test", o.word(), flag(vr.Test(&vs[j])), func() string { return fmt.Sprintf("%q vs %s", s, vs[j].String()) })
				}
			}
		}
	})
}
