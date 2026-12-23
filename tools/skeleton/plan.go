package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// placed is the file of check/ for each function that has one, filled by write.
var placed = map[*fn]string{}

// left gives the functions of a Blood file whose body still has a base.todo, by name.
func left(path string) map[string]bool {
	b, err := os.ReadFile(path)
	check(err)
	def := regexp.MustCompile(`^(?:pub |priv )?fn ([A-Za-z_][\w.]*)`)
	out := map[string]bool{}
	name := ""
	for _, l := range strings.Split(string(b), "\n") {
		if m := def.FindStringSubmatch(l); m != nil {
			name = m[1]
		}
		if strings.Contains(l, "base.todo") {
			out[name] = true
		}
	}
	return out
}

// listPlan prints the size of each parcel, what is left to do, and how many functions of other parcels it calls.
func listPlan(root string) {
	parcel, title := map[string]string{}, map[string]string{}
	var order []string
	for _, l := range lines("parcels.txt") {
		head, files, _ := strings.Cut(l, ": ")
		n, about, _ := strings.Cut(head, " ")
		order, title[n] = append(order, n), about
		for _, f := range strings.Fields(files) {
			parcel[f+".blood"] = n
		}
	}
	todo := map[string]map[string]bool{}
	loc, count, open := map[string]int{}, map[string]int{}, map[string]int{}
	calls := map[string]map[string]map[*fn]bool{}
	callers := map[*fn]int{} // from other parcels
	byObj := map[any]*fn{}
	for f := range placed {
		byObj[f.obj] = f
	}
	for f, file := range placed {
		n := parcel[file]
		if n == "" {
			check(fmt.Errorf("%s is in no parcel", file))
		}
		if todo[file] == nil {
			todo[file] = left(filepath.Join(root, "check", file))
		}
		name, _ := f.signature()
		loc[n] += f.to - f.from + 1
		count[n]++
		if todo[file][name] {
			open[n]++
		}
		if calls[n] == nil {
			calls[n] = map[string]map[*fn]bool{}
		}
		for o := range f.uses {
			if g := byObj[origin(o)]; g != nil && parcel[placed[g]] != n {
				m := parcel[placed[g]]
				if calls[n][m] == nil {
					calls[n][m] = map[*fn]bool{}
				}
				calls[n][m][g] = true
				callers[g]++
			}
		}
	}
	wanted := map[string][]*fn{}
	for g := range callers {
		if name, _ := g.signature(); todo[placed[g]][name] {
			wanted[parcel[placed[g]]] = append(wanted[parcel[placed[g]]], g)
		}
	}
	total := [3]int{}
	for _, n := range order {
		var to []string
		for m := range calls[n] {
			to = append(to, m)
		}
		sort.Slice(to, func(i, j int) bool { return len(calls[n][to[i]]) > len(calls[n][to[j]]) })
		var s []string
		for _, m := range to {
			s = append(s, fmt.Sprintf("%s:%d", m, len(calls[n][m])))
		}
		fmt.Printf("%2s %-36s %5d lines of Go %4d functions %4d with a todo   calls %s\n", n, title[n], loc[n], count[n], open[n], strings.Join(s, " "))
		w := wanted[n]
		sort.Slice(w, func(i, j int) bool {
			if callers[w[i]] != callers[w[j]] {
				return callers[w[i]] > callers[w[j]]
			}
			return w[i].name < w[j].name
		})
		fmt.Print("   first:")
		for _, g := range w[:min(len(w), 12)] {
			fmt.Printf(" %s:%d", strings.TrimPrefix(g.name, "Checker."), callers[g])
		}
		fmt.Println()
		total[0], total[1], total[2] = total[0]+loc[n], total[1]+count[n], total[2]+open[n]
	}
	fmt.Printf("%d lines, %d functions, %d with a todo. `calls 3:40` means: calls 40 functions of parcel 3; `first` are those that others wait for, with the number of callers.\n", total[0], total[1], total[2])
}
