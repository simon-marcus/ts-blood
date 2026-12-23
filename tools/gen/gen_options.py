#!/usr/bin/env python3
"""Generate options' core structures, option declarations and generated parsing/serialization from Go's tsoptions and core."""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
REF = ROOT / ".ref/typescript/tsc/internal"
TSO = REF / "tsoptions"


def snake(s):
    s = s.replace("JSDoc", "Jsdoc")
    s = re.sub(r"([A-Z]+)([A-Z][a-z])", r"\1_\2", s)
    return re.sub(r"([a-z0-9])([A-Z])", r"\1_\2", s).lower()


def blood_str(s):
    out = []
    for ch in s:
        if ch == "\\":
            out.append("\\\\")
        elif ch == '"':
            out.append('\\"')
        elif ch == "\n":
            out.append("\\n")
        elif ch == "\r":
            out.append("\\r")
        elif ch == "\t":
            out.append("\\t")
        elif ord(ch) < 32 or ord(ch) == 127:
            raise ValueError(f"unexpected control character in string: {s!r}")
        else:
            out.append(ch)
    return '"' + "".join(out) + '"'


def go_string(tok):
    tok = tok.strip()
    if tok.startswith('"') and tok.endswith('"'):
        body = tok[1:-1]
        out = []
        i = 0
        while i < len(body):
            c = body[i]
            if c == "\\":
                i += 1
                e = body[i]
                if e == "n": out.append("\n")
                elif e == "r": out.append("\r")
                elif e == "t": out.append("\t")
                elif e == "\\": out.append("\\")
                elif e == '"': out.append('"')
                elif e == "x":
                    out.append(chr(int(body[i+1:i+3], 16))); i += 2
                elif e == "u":
                    out.append(chr(int(body[i+1:i+5], 16))); i += 4
                else:
                    raise ValueError("go escape " + e)
            else:
                out.append(c)
            i += 1
        return "".join(out)
    if tok.startswith("`") and tok.endswith("`"):
        return tok[1:-1]
    raise ValueError("not a string: " + tok)


# --- diagnostic messages -----------------------------------------------------
def load_messages():
    diag_go = (REF / "diagnostics/diagnostics_generated.go").read_text()
    var_to_key = {}
    for m in re.finditer(r"var (\w+) = &Message\{.*?\bkey: \"([^\"]+)\"", diag_go, re.S):
        var_to_key[m.group(1)] = m.group(2)
    keys = []
    for line in (ROOT / "diag/messages.blood").read_text().splitlines():
        m = re.match(r"\s*MessageInfo \{.*key: \"([^\"]*)\".*\},?$", line)
        if m:
            keys.append(m.group(1))
    id_to_const = {}
    for m in re.finditer(r"pub const (\w+): Message = Message \{ id: (\d+) \}", (ROOT / "diag/messages.blood").read_text()):
        id_to_const[int(m.group(2))] = m.group(1)
    key_to_const = {}
    for idx, key in enumerate(keys[1:], start=1):
        key_to_const[key] = id_to_const[idx]
    return var_to_key, key_to_const


DIAG_VAR_TO_KEY, KEY_TO_CONST = load_messages()


def diag_ref(token):
    token = token.strip()
    if token == "" or token == "nil":
        return "diag.Message.none()"
    if not token.startswith("diagnostics."):
        raise ValueError("not a diagnostic: " + token)
    var = token[len("diagnostics."):]
    key = DIAG_VAR_TO_KEY[var]
    return "diag." + KEY_TO_CONST[key]


# --- balanced literal scanning ----------------------------------------------
def find_balanced(s, start, open_ch="{", close_ch="}"):
    assert s[start] == open_ch, (start, s[start:start+20])
    depth = 0
    i = start
    in_str = None
    while i < len(s):
        c = s[i]
        if in_str:
            if in_str == '"' and c == "\\":
                i += 2
                continue
            if in_str == "`":
                if c == "`": in_str = None
            elif c == '"':
                in_str = None
        else:
            if c == '"' or c == "`":
                in_str = c
            elif c == open_ch:
                depth += 1
            elif c == close_ch:
                depth -= 1
                if depth == 0:
                    return i
        i += 1
    raise ValueError("unbalanced")


def split_blocks(content):
    """Split a Go slice body `{...}, {...}` into each top-level brace block."""
    blocks = []
    i = 0
    while i < len(content):
        c = content[i]
        if c == "{":
            end = find_balanced(content, i)
            blocks.append(content[i+1:end])
            i = end + 1
        else:
            i += 1
    return blocks


def parse_option_fields(block):
    fields = {}
    for line in block.splitlines():
        line = line.strip()
        if not line or line.startswith("//"):
            continue
        m = re.match(r"(\w+):\s*(.*?),?$", line)
        if not m:
            raise ValueError("bad option field line: " + line)
        fields[m.group(1)] = m.group(2).strip().rstrip(",")
    return fields


def extract_var(s, decl):
    i = s.index(decl)
    if decl.endswith("{"):
        end = find_balanced(s, i + len(decl) - 1)
        return s[i + len(decl):end]
    j = i + len(decl)
    while s[j] in " \t":
        j += 1
    if s[j] == "{":
        end = find_balanced(s, j)
        return s[j+1:end]
    raise ValueError("expected { for " + decl)


def option_kind(v):
    return {
        "CommandLineOptionTypeString": ".String",
        "CommandLineOptionTypeNumber": ".Number",
        "CommandLineOptionTypeBoolean": ".Boolean",
        "CommandLineOptionTypeObject": ".Object",
        "CommandLineOptionTypeList": ".List",
        "CommandLineOptionTypeListOrElement": ".ListOrElement",
        "CommandLineOptionTypeEnum": ".Enum",
    }[v]


def path_kind(v):
    if v == "CommandLineOptionPathKindNone":
        return ".None"
    return "." + v[len("CommandLineOptionPathKind"):]


# --- main generation ---------------------------------------------------------
def main():
    decl_src = (TSO / "declarations_generated.go").read_text()
    gen_src = (TSO / "options_generated.go").read_text()

    # Options declarations
    common = [parse_option_fields(b) for b in split_blocks(
        extract_var(decl_src, "var commonOptionsWithBuild = []*CommandLineOption{"))]
    compiler = [parse_option_fields(b) for b in split_blocks(
        extract_var(decl_src, "var optionsForCompiler = []*CommandLineOption{"))]
    tacq = [parse_option_fields(b) for b in split_blocks(
        extract_var(decl_src, "var typeAcquisitionDecls = []*CommandLineOption{"))]
    build_extra = [parse_option_fields(b) for b in split_blocks(
        extract_var(decl_src, "var OptionsForBuild = []*CommandLineOption{"))]
    tsc_build = parse_option_fields(extract_var(decl_src, "var TscBuildOption = CommandLineOption{"))
    elements_raw = extract_var(decl_src, "var commandLineOptionElements = map[string]*CommandLineOption{")
    elements = {}
    i = 0
    while i < len(elements_raw):
        m = re.match(r'\s*"([^"]+)":\s*\{', elements_raw[i:])
        if not m:
            i += 1
            continue
        start = i + m.end() - 1
        end = find_balanced(elements_raw, start)
        elements[m.group(1)] = parse_option_fields(elements_raw[start+1:end])
        i = end + 1

    # order of commandLineOptionElements keys as in Go map (lookup by name only, order irrelevant)
    element_keys = list(elements.keys())

    # Build index map for elements
    N0 = len(common)
    N1 = len(compiler)
    N2 = len(tacq)
    N3 = 1 + len(build_extra)  # TscBuildOption + optionsForBuild
    N4 = len(element_keys)
    element_index = {k: N0 + N1 + N2 + N3 + j for j, k in enumerate(element_keys)}
    # pseudo declarations start at N0+N1+N2+N3+N4
    P0 = N0 + N1 + N2 + N3 + N4
    pseudo_names = [
        "compilerOptionsDeclaration",
        "typeAcquisitionDeclaration",
        "extendsOptionDeclaration",
        "extendsElementDeclaration",
        "compileOnSaveCommandLineOption",
        "tsconfigRootOptionsMap",
        "rootReferencesDeclaration",
        "rootContentMappersDeclaration",
        "rootFilesDeclaration",
        "rootIncludeDeclaration",
        "rootExcludeDeclaration",
    ]
    pseudo_index = {n: P0 + j for j, n in enumerate(pseudo_names)}

    def kind_ref(v):
        return option_kind(v)

    def option_struct(fields, special_elements=None):
        special_options = special_elements
        name = blood_str(go_string(fields.get("Name", '""')))
        short = blood_str(go_string(fields.get("ShortName", '""')))
        kind = kind_ref(fields["Kind"])
        pk = path_kind(fields.get("PathKind", "CommandLineOptionPathKindNone"))
        is_file = "true" if fields.get("IsFilePath") == "true" else "false"
        ts_only = "true" if fields.get("IsTSConfigOnly") == "true" else "false"
        cli_only = "true" if fields.get("IsCommandLineOnly") == "true" else "false"
        desc = diag_ref(fields.get("Description", ""))
        cat = diag_ref(fields.get("Category", ""))
        show = "true" if fields.get("ShowInSimplifiedHelpView") == "true" else "false"
        extra = ".Locale" if fields.get("extraValidation") == "extraValidationLocale" else ".None"
        minval = fields.get("minValue", "0")
        preserve = "true" if fields.get("listPreserveFalsyValues") == "true" else "false"
        default = fields.get("DefaultValueDescription")
        dk, db, di, dt, dm = ".None", "false", "0", '""', "diag.Message.none()"
        if default is not None:
            if default == "true" or default == "false":
                dk, db = ".Bool", default
            elif re.match(r"^-?\d+$", default):
                dk, di = ".Int", default
            elif default.startswith('"'):
                dk, dt = ".Text", blood_str(go_string(default))
            elif default == "nil":
                dk = ".None"
            elif default == "core.TSUnknown":
                dk = ".TristateUnknown"
            elif default.startswith("core.ScriptTarget"):
                dk = ".Enum"
                # record the enum name as text
                dt = blood_str(default[len("core."):])
            elif default.startswith("diagnostics."):
                dk, dm = ".Message", diag_ref(default)
            else:
                raise ValueError("default value " + default)
        elt = "NO_ELEMENT"
        elt_name = fields.get("Name", "")
        if elt_name.startswith('"') and go_string(elt_name) in element_index:
            elt = str(element_index[go_string(elt_name)])
        opt_map = ".None"
        if special_elements is not None:
            opt_map = special_elements
        return (
            "    CommandLineOption {\n"
            f"        name: {name},\n"
            f"        short_name: {short},\n"
            f"        kind: {kind},\n"
            f"        path_kind: {pk},\n"
            f"        is_file_path: {is_file},\n"
            f"        is_tsconfig_only: {ts_only},\n"
            f"        is_command_line_only: {cli_only},\n"
            f"        description: {desc},\n"
            f"        default_kind: {dk},\n"
            f"        default_bool: {db},\n"
            f"        default_int: {di},\n"
            f"        default_text: {dt},\n"
            f"        default_message: {dm},\n"
            f"        show_in_simplified_help_view: {show},\n"
            f"        category: {cat},\n"
            f"        extra_validation: {extra},\n"
            f"        min_value: {minval},\n"
            f"        list_preserve_falsy_values: {preserve},\n"
            f"        element_decl: {elt},\n"
            f"        element_options: {opt_map},\n"
            "    },"
        )

    entries = []
    for f in common:
        entries.append(option_struct(f))
    for f in compiler:
        entries.append(option_struct(f))
    for f in tacq:
        entries.append(option_struct(f))
    entries.append(option_struct(tsc_build))
    for f in build_extra:
        entries.append(option_struct(f))
    for k in element_keys:
        entries.append(option_struct(elements[k]))
    # pseudo declarations
    entries.append(option_struct({"Name": '"compilerOptions"', "Kind": "CommandLineOptionTypeObject"}, ".CompilerOptions"))
    entries.append(option_struct({"Name": '"typeAcquisition"', "Kind": "CommandLineOptionTypeObject"}, ".TypeAcquisition"))
    entries.append(option_struct({
        "Name": '"extends"', "Kind": "CommandLineOptionTypeListOrElement",
        "Category": "diagnostics.File_Management"
    }, ".Extends"))
    entries.append(option_struct({
        "Name": '"extends"', "Kind": "CommandLineOptionTypeString",
        "PathKind": "CommandLineOptionPathKindConfigLocator"
    }))
    entries.append(option_struct({"Name": '"compileOnSave"', "Kind": "CommandLineOptionTypeBoolean", "DefaultValueDescription": "false"}))
    entries.append(option_struct({"Name": '"undefined"', "Kind": "CommandLineOptionTypeObject"}, ".TsconfigRoot"))
    entries.append(option_struct({"Name": '"references"', "Kind": "CommandLineOptionTypeList"}))
    entries.append(option_struct({"Name": '"contentMappers"', "Kind": "CommandLineOptionTypeList"}))
    entries.append(option_struct({"Name": '"files"', "Kind": "CommandLineOptionTypeList"}))
    entries.append(option_struct({"Name": '"include"', "Kind": "CommandLineOptionTypeList"}))
    entries.append(option_struct({"Name": '"exclude"', "Kind": "CommandLineOptionTypeList"}))

    # enum maps
    def enum_entries(var):
        body = extract_var(decl_src, f"var {var} = collections.NewOrderedMapFromList([]collections.MapEntry[string, any]{{")
        out = []
        for m in re.finditer(r'\{Key:\s*"([^"]+)",\s*Value:\s*([^}]+?)\},', body):
            key = m.group(1)
            val = m.group(2).strip()
            if val.startswith('"'):
                out.append((key, (".Text", blood_str(go_string(val)))))
            else:
                out.append((key, (".Enum", val)))
        return out

    lib_entries = enum_entries("LibMap")
    enum_map_vars = {
        "moduleResolution": ("moduleResolutionOptionMap", "ModuleResolutionKind"),
        "module": ("moduleOptionMap", "ModuleKind"),
        "target": ("targetOptionMap", "ScriptTarget"),
        "moduleDetection": ("moduleDetectionOptionMap", "ModuleDetectionKind"),
        "jsx": ("jsxOptionMap", "JsxEmit"),
        "newLine": ("newLineOptionMap", "NewLineKind"),
    }
    other_maps = {}
    for name, (var, enum_type) in enum_map_vars.items():
        body = extract_var(decl_src, f"var {var} = collections.NewOrderedMapFromList([]collections.MapEntry[string, any]{{")
        rows = []
        for m in re.finditer(r'\{Key:\s*"([^"]+)",\s*Value:\s*core\.(\w+)\},', body):
            rows.append((m.group(1), m.group(2)[len(enum_type):]))
        other_maps[name] = rows

    # special indices
    consts = []
    consts.append(f"pub const OPTIONS_COMMON_COUNT: u32 = {N0}")
    consts.append(f"pub const OPTIONS_COMPILER_COUNT: u32 = {N1}")
    consts.append(f"pub const TYPE_ACQUISITION_FIRST: u32 = {N0 + N1}")
    consts.append(f"pub const TYPE_ACQUISITION_COUNT: u32 = {N2}")
    consts.append(f"pub const BUILD_FIRST: u32 = {N0 + N1 + N2}")
    consts.append(f"pub const BUILD_COUNT: u32 = {N3}")
    consts.append(f"pub const ELEMENTS_FIRST: u32 = {N0 + N1 + N2 + N3}")
    consts.append(f"pub const ELEMENTS_COUNT: u32 = {N4}")
    for n in pseudo_names:
        consts.append(f"pub const {snake(n).upper()}: u32 = {pseudo_index[n]}")
    for k in element_keys:
        consts.append(f"pub const ELEMENT_{snake(k).upper()}: u32 = {element_index[k]}")
    consts.append(f"pub const DECLS_COUNT: u32 = {P0 + len(pseudo_names)}")

    # enum map tables
    enum_tables = []
    def emit_enum_table(name, rows, value_type):
        lines = [f"const {name}: [(str, {value_type}); {len(rows)}] = ["]
        for key, (tag, val) in rows:
            if value_type == "i32":
                lines.append(f"    ({blood_str(key)}, {val}),")
            else:
                lines.append(f"    ({blood_str(key)}, {val}),")
        lines.append("]")
        return "\n".join(lines)
    lib_lines = ["const LIB_MAP: [(str, str); %d] = [" % len(lib_entries)]
    for key, (_, val) in lib_entries:
        lib_lines.append(f"    ({blood_str(key)}, {val}),")
    lib_lines.append("]")
    enum_tables.append("\n".join(lib_lines))
    for name, rows in other_maps.items():
        lines = [f"const {name.upper()}_MAP: [(str, i32); {len(rows)}] = ["]
        for key, variant in rows:
            lines.append(f"    ({blood_str(key)}, {ENUM_VARIANT_VALUE[name][variant]}),")
        lines.append("]")
        enum_tables.append("\n".join(lines))

    # targetToLibMap
    target_lib = []
    body = extract_var(decl_src, "var targetToLibMap = map[core.ScriptTarget]string{")
    for m in re.finditer(r'core\.ScriptTarget(\w+):\s*"([^"]+)"', body):
        target_lib.append((m.group(1), m.group(2)))
    tl_lines = [f"const TARGET_TO_LIB: [(i32, str); {len(target_lib)}] = ["]
    for variant, lib in target_lib:
        tl_lines.append(f"    ({SCRIPT_TARGET_VALUES[variant]}, {blood_str(lib)}),")
    tl_lines.append("]")
    enum_tables.append("\n".join(tl_lines))

    # deprecated sets
    dep_rows = []
    dep_body = extract_var(decl_src, "var commandLineOptionDeprecated = map[string]*collections.Set[string]{")
    for m in re.finditer(r'"(\w+)":\s*collections\.NewSetFromItems\((.*?)\),', dep_body, re.S):
        opts = [x.strip().strip('"') for x in m.group(2).split(",") if x.strip()]
        dep_rows.append((m.group(1), opts))
    dep_lines = []
    for name, opts in dep_rows:
        arr = ", ".join(blood_str(x) for x in opts)
        dep_lines.append(f"const DEPRECATED_{snake(name).upper()}: [str; {len(opts)}] = [{arr}]")

    # ---- write declarations file ----
    decl_out = [
        "// Code generated by tools/gen/gen_options.py from Go's declarations_generated.go. Do not edit.",
        "namespace options",
        "",
    ] + consts + [""] + enum_tables + [""] + dep_lines + ["",
        f"pub const DECLS: [CommandLineOption; {P0 + len(pseudo_names)}] = [",
    ] + entries + ["]", ""]
    (ROOT / "options/decl_gen.blood").write_text("\n".join(decl_out))

    print("wrote options/decl_gen.blood", len(entries), "declarations;", len(lib_entries), "libs")


# enum variant numeric values (blood values matching Go)
ENUM_VARIANT_VALUE = {
    "moduleResolution": {
        "Node16": 3, "NodeNext": 99, "Bundler": 100, "Classic": 1, "Node10": 2,
    },
    "module": {
        "CommonJS": 1, "AMD": 2, "System": 4, "UMD": 3, "ES2015": 5, "ES2020": 6,
        "ES2022": 7, "ESNext": 99, "Node16": 100, "Node18": 101, "Node20": 102,
        "NodeNext": 199, "Preserve": 200,
    },
    "target": {
        "ES5": 1, "ES2015": 2, "ES2016": 3, "ES2017": 4, "ES2018": 5, "ES2019": 6,
        "ES2020": 7, "ES2021": 8, "ES2022": 9, "ES2023": 10, "ES2024": 11,
        "ES2025": 12, "ES2026": 13, "ESNext": 99,
    },
    "moduleDetection": {"Auto": 1, "Legacy": 2, "Force": 3},
    "jsx": {
        "Preserve": 1, "React": 2, "ReactNative": 3, "ReactJSX": 4, "ReactJSXDev": 5,
    },
    "newLine": {"CRLF": 1, "LF": 2},
}

SCRIPT_TARGET_VALUES = {
    "None": 0, "ES5": 1, "ES2015": 2, "ES2016": 3, "ES2017": 4, "ES2018": 5,
    "ES2019": 6, "ES2020": 7, "ES2021": 8, "ES2022": 9, "ES2023": 10,
    "ES2024": 11, "ES2025": 12, "ES2026": 13, "ESNext": 99, "JSON": 100,
    "Latest": 99, "LatestStandard": 13,
}

if __name__ == "__main__":
    main()


# ---- core types, equality, clone, JSON -------------------------------------
def parse_struct_fields(src, type_name):
    i = src.index(f"type {type_name} struct {{")
    j = find_balanced(src, src.index("{", i))
    body = src[src.index("{", i)+1:j]
    fields = []
    for line in body.splitlines():
        line = line.strip()
        if not line or line.startswith("//"):
            continue
        if line.startswith("_ "):
            continue
        m = re.match(r"(\w+)\s+(.*?)\s+`json:\"([^\",]+)(?:,[^\"]*)?\"", line)
        if not m:
            raise ValueError(f"cannot parse field line in {type_name}: {line}")
        fields.append((m.group(1), m.group(2), m.group(3)))
    return fields


def core_type_kind(go_type):
    if go_type == "Tristate":
        return "tristate"
    if go_type in ("string", "tspath.RootedDirectoryPath", "tspath.RootedFilePath", "tspath.RootedPath", "tspath.SourceMapLocation"):
        return "str"
    if go_type in ("[]string", "[]tspath.RootedDirectoryPath"):
        return "strlist"
    if go_type == "[]PluginImport":
        return "plugins"
    if go_type == "*int":
        return "intptr"
    if go_type == "*collections.OrderedMap[string, []string]":
        return "paths"
    if go_type in ("JsxEmit", "ModuleKind", "ModuleResolutionKind", "ModuleDetectionKind", "NewLineKind", "ScriptTarget"):
        return "enum:" + go_type
    raise ValueError("unknown go type " + go_type)


DEFAULT_ENUM_VARIANT = {
    "JsxEmit": ".None",
    "ModuleKind": ".None",
    "ModuleResolutionKind": ".Unknown",
    "ModuleDetectionKind": ".None",
    "NewLineKind": ".None",
    "ScriptTarget": ".None",
}


def emit_core(gen_src):
    co_fields = parse_struct_fields(gen_src, "CompilerOptions")
    plugin_fields = parse_struct_fields(gen_src, "PluginImport")
    ta_fields = parse_struct_fields(gen_src, "TypeAcquisition")
    build_fields = parse_struct_fields(gen_src, "BuildOptions")

    out = []
    out.append("// Code generated by tools/gen/gen_options.py from Go's core/options_generated.go. Do not edit.")
    out.append("namespace options")
    out.append("")

    # Enums
    enums = {
        "Tristate": (["TSUnknown", "TSFalse", "TSTrue"], {"TSUnknown": 0, "TSFalse": 1, "TSTrue": 2}),
        "ModuleDetectionKind": (["None", "Auto", "Legacy", "Force"], {"None": 0, "Auto": 1, "Legacy": 2, "Force": 3}),
        "ModuleKind": (
            ["None", "CommonJS", "AMD", "UMD", "System", "ES2015", "ES2020", "ES2022", "ESNext", "Node16", "Node18", "Node20", "NodeNext", "Preserve"],
            {"None": 0, "CommonJS": 1, "AMD": 2, "UMD": 3, "System": 4, "ES2015": 5, "ES2020": 6, "ES2022": 7, "ESNext": 99, "Node16": 100, "Node18": 101, "Node20": 102, "NodeNext": 199, "Preserve": 200},
        ),
        "ModuleResolutionKind": (
            ["Unknown", "Classic", "Node10", "Node16", "NodeNext", "Bundler"],
            {"Unknown": 0, "Classic": 1, "Node10": 2, "Node16": 3, "NodeNext": 99, "Bundler": 100},
        ),
        "NewLineKind": (["None", "CRLF", "LF"], {"None": 0, "CRLF": 1, "LF": 2}),
        "ScriptTarget": (
            ["None", "ES5", "ES2015", "ES2016", "ES2017", "ES2018", "ES2019", "ES2020", "ES2021", "ES2022", "ES2023", "ES2024", "ES2025", "ES2026", "ESNext", "JSON"],
            {"None": 0, "ES5": 1, "ES2015": 2, "ES2016": 3, "ES2017": 4, "ES2018": 5, "ES2019": 6, "ES2020": 7, "ES2021": 8, "ES2022": 9, "ES2023": 10, "ES2024": 11, "ES2025": 12, "ES2026": 13, "ESNext": 99, "JSON": 100},
        ),
        "JsxEmit": (["None", "Preserve", "React", "ReactNative", "ReactJSX", "ReactJSXDev"], {"None": 0, "Preserve": 1, "React": 2, "ReactNative": 3, "ReactJSX": 4, "ReactJSXDev": 5}),
        "ScriptKind": (["Unknown", "JS", "JSX", "TS", "TSX", "JSON"], {"Unknown": 0, "JS": 1, "JSX": 2, "TS": 3, "TSX": 4, "JSON": 6}),
        "LanguageVariant": (["Standard", "JSX"], {"Standard": 0, "JSX": 1}),
    }
    other_enums = {"ModuleDetectionKind", "ModuleKind", "ModuleResolutionKind", "NewLineKind", "ScriptTarget", "JsxEmit"}
    for name, (variants, values) in enums.items():
        has_other = name in other_enums
        out.append("@derive(Copy, Eq, Hash)" if has_other else "@derive(Copy, Eq, Ord, Hash)")
        out.append(f"pub enum {name} {{")
        for v in variants:
            out.append(f"    {v},")
        if has_other:
            out.append("    Other(i32),")
        out.append("}")
        out.append(f"pub fn {name}.value(e: {name}) -> i32 {{")
        out.append("    match e {")
        for v in variants:
            out.append(f"        .{v} => {values[v]},")
        if has_other:
            out.append("        .Other(v) => v,")
        out.append("    }")
        out.append("}")
        out.append(f"pub fn {snake(name)}_from_value(v: i32) -> Option<{name}> {{")
        out.append("    match v {")
        for v in variants:
            out.append(f"        {values[v]} => .Some(.{v}),")
        out.append("        _ => .None,")
        out.append("    }")
        out.append("}")
        if has_other:
            out.append(f"pub fn {snake(name)}_cast(v: i32) -> {name} {{")
            out.append("    match v {")
            for v in variants:
                out.append(f"        {values[v]} => .{v},")
            out.append("        _ => .Other(v),")
            out.append("    }")
            out.append("}")
        out.append("")

    out.append("pub const SCRIPT_TARGET_LATEST: ScriptTarget = .ESNext")
    out.append("pub const SCRIPT_TARGET_LATEST_STANDARD: ScriptTarget = .ES2026")
    out.append("pub const RESOLUTION_MODE_NONE: ModuleKind = .None")
    out.append("pub const RESOLUTION_MODE_COMMONJS: ModuleKind = .CommonJS")
    out.append("pub const RESOLUTION_MODE_ESM: ModuleKind = .ESNext")
    out.append("")

    out.append("pub struct PluginImport {")
    for fname, ftype, jname in plugin_fields:
        out.append(f"    pub {snake(fname)}: str = \"\"")
    out.append("}")
    out.append("")

    out.append("pub struct CompilerOptions {")
    for fname, ftype, jname in co_fields:
        kind = core_type_kind(ftype)
        bname = snake(fname)
        if kind == "tristate":
            out.append(f"    pub {bname}: Tristate = .TSUnknown")
        elif kind == "str":
            out.append(f"    pub {bname}: str = \"\"")
        elif kind == "strlist":
            out.append(f"    pub {bname}: Option<Vec<str>> = .None")
        elif kind == "plugins":
            out.append(f"    pub {bname}: Option<Vec<PluginImport>> = .None")
        elif kind == "intptr":
            out.append(f"    pub {bname}: Option<i64> = .None")
        elif kind == "paths":
            out.append(f"    pub {bname}: Option<Paths> = .None")
        elif kind.startswith("enum:"):
            etype = kind[len("enum:"):]
            out.append(f"    pub {bname}: {etype} = {DEFAULT_ENUM_VARIANT[etype]}")
    out.append("}")
    out.append("")

    out.append("pub struct TypeAcquisition {")
    for fname, ftype, jname in ta_fields:
        kind = core_type_kind(ftype)
        bname = snake(fname)
        if kind == "tristate":
            out.append(f"    pub {bname}: Tristate = .TSUnknown")
        elif kind == "strlist":
            out.append(f"    pub {bname}: Option<Vec<str>> = .None")
        else:
            raise ValueError("unexpected TypeAcquisition field type " + ftype)
    out.append("}")
    out.append("")

    out.append("pub struct BuildOptions {")
    for fname, ftype, jname in build_fields:
        kind = core_type_kind(ftype)
        bname = snake(fname)
        if kind == "tristate":
            out.append(f"    pub {bname}: Tristate = .TSUnknown")
        elif kind == "intptr":
            out.append(f"    pub {bname}: Option<i64> = .None")
        else:
            raise ValueError("unexpected BuildOptions field type " + ftype)
    out.append("}")
    out.append("")

    # Clone CompilerOptions
    out.append("pub fn CompilerOptions.shallow_clone(o: CompilerOptions) -> CompilerOptions {")
    out.append("    CompilerOptions {")
    for fname, ftype, jname in co_fields:
        kind = core_type_kind(ftype)
        bname = snake(fname)
        if kind in ("tristate",) or kind.startswith("enum:"):
            out.append(f"        {bname}: o.{bname},")
        elif kind == "str":
            out.append(f"        {bname}: o.{bname}.clone(),")
        elif kind in ("strlist", "plugins", "intptr", "paths"):
            out.append(f"        {bname}: o.{bname}.clone(),")
    out.append("    }")
    out.append("}")
    out.append("")

    # Equals CompilerOptions
    out.append("pub fn CompilerOptions.equals(a: CompilerOptions, b: CompilerOptions) -> bool {")
    for fname, ftype, jname in co_fields:
        kind = core_type_kind(ftype)
        bname = snake(fname)
        if kind == "tristate" or kind.startswith("enum:"):
            out.append(f"    if a.{bname} != b.{bname} {{ return false }}")
        elif kind == "str":
            out.append(f"    if a.{bname} != b.{bname} {{ return false }}")
        elif kind == "strlist":
            out.append(f"    if !opt_str_slices_equal(a.{bname}, b.{bname}) {{ return false }}")
        elif kind == "plugins":
            out.append(f"    if !opt_plugins_equal(a.{bname}, b.{bname}) {{ return false }}")
        elif kind == "intptr":
            out.append(f"    if a.{bname} != b.{bname} {{ return false }}")
        elif kind == "paths":
            out.append(f"    if !opt_paths_equal(a.{bname}, b.{bname}) {{ return false }}")
    out.append("    true")
    out.append("}")
    out.append("")

    # Clone TypeAcquisition
    out.append("pub fn TypeAcquisition.shallow_clone(t: TypeAcquisition) -> TypeAcquisition {")
    out.append("    TypeAcquisition {")
    for fname, ftype, jname in ta_fields:
        kind = core_type_kind(ftype)
        bname = snake(fname)
        if kind == "tristate":
            out.append(f"        {bname}: t.{bname},")
        else:
            out.append(f"        {bname}: t.{bname}.clone(),")
    out.append("    }")
    out.append("}")
    out.append("")

    out.append("pub fn TypeAcquisition.equals(a: TypeAcquisition, b: TypeAcquisition) -> bool {")
    for fname, ftype, jname in ta_fields:
        kind = core_type_kind(ftype)
        bname = snake(fname)
        if kind == "tristate":
            out.append(f"    if a.{bname} != b.{bname} {{ return false }}")
        else:
            # Go slices.Equal: nil and empty compare equal
            out.append(f"    if !opt_str_slices_equal_nullable(a.{bname}, b.{bname}) {{ return false }}")
    out.append("    true")
    out.append("}")
    out.append("")

    # JSON writers
    def json_write_fields(fields, prefix="o"):
        for fname, ftype, jname in fields:
            kind = core_type_kind(ftype)
            bname = snake(fname)
            key = blood_str(jname)
            if kind == "tristate":
                out.append(f"    if {prefix}.{bname} != .TSUnknown {{ w.key(b{key}); w.bool({prefix}.{bname} is .TSTrue) }}")
            elif kind == "str":
                out.append(f"    if {prefix}.{bname} != \"\" {{ w.key(b{key}); w.str_bytes({prefix}.{bname}) }}")
            elif kind == "strlist":
                out.append(f"    if {prefix}.{bname} is .Some(values) {{ w.key(b{key}); write_str_array_json(mut w, values) }}")
            elif kind == "plugins":
                out.append(f"    if {prefix}.{bname} is .Some(values) {{ w.key(b{key}); write_plugins_json(mut w, values) }}")
            elif kind == "intptr":
                out.append(f"    if {prefix}.{bname} is .Some(value) {{ w.key(b{key}); w.i64(value) }}")
            elif kind == "paths":
                out.append(f"    if {prefix}.{bname} is .Some(values) {{ w.key(b{key}); write_paths_json(mut w, values) }}")
            elif kind.startswith("enum:"):
                out.append(f"    if {prefix}.{bname}.value() != 0 {{ w.key(b{key}); w.i64({prefix}.{bname}.value().to_i64()) }}")

    out.append("fn write_str_array_json(mut w: base.json.Writer, values: [str]) {")
    out.append("    w.begin_array()")
    out.append("    for item in values { w.str_bytes(item) }")
    out.append("    w.end_array()")
    out.append("}")
    out.append("")
    out.append("fn write_edit_str_array_json(mut w: base.json.Writer, values: Option<Vec<str>>) {")
    out.append("    match values {")
    out.append("        .Some(items) => write_str_array_json(mut w, items),")
    out.append("        .None => w.null(),")
    out.append("    }")
    out.append("}")
    out.append("")
    out.append("fn write_plugins_json(mut w: base.json.Writer, values: [PluginImport]) {")
    out.append("    w.begin_array()")
    out.append("    for plugin in values {")
    out.append("        w.begin_object()")
    out.append("        w.key(b\"name\")")
    out.append("        w.str_bytes(plugin.name)")
    out.append("        w.end_object()")
    out.append("    }")
    out.append("    w.end_array()")
    out.append("}")
    out.append("")
    out.append("fn write_paths_json(mut w: base.json.Writer, values: Paths) {")
    out.append("    w.begin_object()")
    out.append("    for entry in values.entries() {")
    out.append("        w.key(entry.0)")
    out.append("        write_edit_str_array_json(mut w, entry.1)")
    out.append("    }")
    out.append("    w.end_object()")
    out.append("}")
    out.append("")
    out.append("pub fn write_compiler_options_json(mut w: base.json.Writer, o: CompilerOptions) {")
    out.append("    w.begin_object()")
    json_write_fields(co_fields)
    out.append("    w.end_object()")
    out.append("}")
    out.append("")
    out.append("pub fn write_type_acquisition_json(mut w: base.json.Writer, o: TypeAcquisition) {")
    out.append("    w.begin_object()")
    json_write_fields(ta_fields)
    out.append("    w.end_object()")
    out.append("}")
    out.append("")
    out.append("pub fn write_build_options_json(mut w: base.json.Writer, o: BuildOptions) {")
    out.append("    w.begin_object()")
    json_write_fields(build_fields)
    out.append("    w.end_object()")
    out.append("}")
    out.append("")
    (ROOT / "options/core_gen.blood").write_text("\n".join(out))


if __name__ == "__main__":
    emit_core((REF / "core/options_generated.go").read_text())


# ---- generated parsing/serialization ----------------------------------------
def extract_func_body(src, name):
    m = re.search(r"^func " + re.escape(name) + r"\b[^\n]*\{\n", src, re.M)
    if not m:
        raise ValueError("function not found: " + name)
    open_brace = src.index("{", m.start())
    end = find_balanced(src, open_brace)
    return src[open_brace + 1:end]


def emit_parse_gen():
    decl_src = (TSO / "declarations_generated.go").read_text()
    gen_src = (TSO / "options_generated.go").read_text()
    core_src = (REF / "core/options_generated.go").read_text()
    co_fields = parse_struct_fields(core_src, "CompilerOptions")
    field_by_go = {f[0]: f for f in co_fields}
    field_by_json = {f[2]: f for f in co_fields}

    # Option declarations metadata for paths
    common = [parse_option_fields(b) for b in split_blocks(
        extract_var(decl_src, "var commonOptionsWithBuild = []*CommandLineOption{"))]
    compiler = [parse_option_fields(b) for b in split_blocks(
        extract_var(decl_src, "var optionsForCompiler = []*CommandLineOption{"))]
    elements_raw = extract_var(decl_src, "var commandLineOptionElements = map[string]*CommandLineOption{")
    elements = {}
    i = 0
    while i < len(elements_raw):
        m = re.match(r'\s*"([^"]+)":\s*\{', elements_raw[i:])
        if not m:
            i += 1
            continue
        start = i + m.end() - 1
        end = find_balanced(elements_raw, start)
        elements[m.group(1)] = parse_option_fields(elements_raw[start+1:end])
        i = end + 1
    decl_by_name = {}
    for f in common + compiler:
        decl_by_name[go_string(f["Name"])] = f

    other_maps = {}
    for name, (var, enum_type) in {
        "moduleResolution": ("moduleResolutionOptionMap", "ModuleResolutionKind"),
        "module": ("moduleOptionMap", "ModuleKind"),
        "target": ("targetOptionMap", "ScriptTarget"),
        "moduleDetection": ("moduleDetectionOptionMap", "ModuleDetectionKind"),
        "jsx": ("jsxOptionMap", "JsxEmit"),
        "newLine": ("newLineOptionMap", "NewLineKind"),
    }.items():
        body = extract_var(decl_src, f"var {var} = collections.NewOrderedMapFromList([]collections.MapEntry[string, any]{{")
        rows = []
        for m in re.finditer(r'\{Key:\s*"([^"]+)",\s*Value:\s*core\.(\w+)\},', body):
            rows.append((m.group(1), m.group(2)[len(enum_type):]))
        other_maps[name] = rows

    out = []
    out.append("// Code generated by tools/gen/gen_options.py from Go's tsoptions/options_generated.go. Do not edit.")
    out.append("namespace options")
    out.append("")

    # ---- parseCompilerOptions switch ----
    body = extract_func_body(gen_src, "parseCompilerOptions")
    sw_start = body.index("switch key {")
    sw_end = find_balanced(body, sw_start + len("switch key "))
    switch_body = body[sw_start + len("switch key {"):sw_end]
    cases = []
    # scan cases line by line
    lines = switch_body.splitlines()
    cur_keys = None
    cur_lines = []
    def flush():
        if cur_keys is not None:
            cases.append((cur_keys, "\n".join(cur_lines).strip()))
    for line in lines:
        stripped = line.strip()
        cm = re.match(r'case (.*):$', stripped)
        if cm:
            flush()
            cur_keys = [go_string(x.strip()) for x in cm.group(1).split(",")]
            cur_lines = []
        elif stripped == "default:":
            flush()
            cur_keys = None
            cur_lines = []
        elif cur_keys is not None:
            cur_lines.append(line)
    flush()

    def translate_expr(expr):
        expr = expr.strip()
        simple = {
            "ParseTristate(value)": "parse_tristate(value)",
            "ParseString(value)": "parse_string(value)",
            "ParseStringArray(value)": "parse_string_array(value)",
            "parseStringMap(value)": "parse_string_map(value)",
            "parseFileName(value)": "parse_file_name(value)",
            "parseDirectoryName(value)": "parse_directory_name(value)",
            "parseFileOrDirectoryName(value)": "parse_file_or_directory_name(value)",
            "parseDirectoryNames(value)": "parse_directory_names(value)",
            "parseNumber(value)": "parse_number(value)",
            "tspath.ToSourceMapLocation(ParseString(value))": "base.path.to_source_map_location(parse_string(value))",
        }
        if expr in simple:
            return simple[expr]
        m = re.match(r"floatOrInt32ToFlag\[core\.(\w+)\]\(value\)", expr)
        if m:
            return f"{snake(m.group(1))}_cast(value_to_i32(value))"
        raise ValueError("unknown parse expr: " + expr)

    out.append("priv fn parse_compiler_options_switch(key: view str, value: base.json.Value, mut all_options: CompilerOptions) -> bool {")
    out.append("    let canonical: str = key.to_owned()")
    out.append("    if compiler_option_map_get(key) is .Some(option) { canonical = option.name }")
    out.append("    match canonical {")
    for keys, block in cases:
        pat = " | ".join(blood_str(k) for k in keys)
        b = block.strip()
        if b.startswith("if libs, ok := value.([]string)"):
            out.append(f"        {pat} => {{ all_options.lib = parse_string_array(value) }},")
            continue
        if b.startswith("if plugins, ok := value.([]any)"):
            out.append(f"        {pat} => {{ if value is .Array(_) {{ all_options.plugins = parse_plugins(value) }} }},")
            continue
        m = re.match(r"allOptions\.(\w+) = (.*)", b)
        if not m:
            raise ValueError("unknown parse block: " + b[:80])
        field = snake(m.group(1))
        expr = translate_expr(m.group(2).strip())
        out.append(f"        {pat} => {{ all_options.{field} = {expr} }},")
    out.append("        _ => return false,")
    out.append("    }")
    out.append("    true")
    out.append("}")
    out.append("")
    out.append("pub fn parse_compiler_options(key: view str, value: base.json.Value, mut all_options: CompilerOptions) {")
    out.append("    if value is .Null { return }")
    out.append("    let _ = parse_compiler_options_switch(key, value, mut all_options)")
    out.append("}")
    out.append("")

    # ---- defaults ----
    out.append("pub fn get_default_compiler_options(config_file_name: view str) -> ParsedCompilerOptions {")
    out.append("    let options = CompilerOptions {}")
    out.append("    if config_file_name != \"\" && base.path.rooted_file_path_base_name(config_file_name) == \"jsconfig.json\" {")
    out.append("        options = CompilerOptions { allow_js: .TSTrue, no_emit: .TSTrue, skip_lib_check: .TSTrue, max_node_module_js_depth: .Some(2) }")
    out.append("    }")
    out.append("    ParsedCompilerOptions { compiler_options: options, unresolved_paths: std.OrderedMap.new<str, base.json.Value>() }")
    out.append("}")
    out.append("")
    out.append("pub fn get_default_type_acquisition(config_file_name: view str) -> TypeAcquisition {")
    out.append("    if config_file_name != \"\" && base.path.rooted_file_path_base_name(config_file_name) == \"jsconfig.json\" {")
    out.append("        return TypeAcquisition { enable: .TSTrue }")
    out.append("    }")
    out.append("    TypeAcquisition {}")
    out.append("}")
    out.append("")

    # ---- ParseTypeAcquisition ----
    body = extract_func_body(gen_src, "ParseTypeAcquisition")
    sw_start = body.index("switch key {")
    sw_end = find_balanced(body, sw_start + len("switch key "))
    switch_body = body[sw_start + len("switch key {"):sw_end]
    out.append("pub fn parse_type_acquisition(key: view str, value: base.json.Value, mut all_options: TypeAcquisition) {")
    out.append("    if value is .Null { return }")
    out.append("    match key {")
    for m in re.finditer(r'case "(\w+)":\s*\n\s*allOptions\.(\w+) = (\w+)\(value\)', switch_body):
        key, field, fn = m.groups()
        fnmap = {"ParseTristate": "parse_tristate", "ParseStringArray": "parse_string_array", "ParseString": "parse_string"}
        out.append(f"        \"{key}\" => {{ all_options.{snake(field)} = {fnmap[fn]}(value) }},")
    out.append("        _ => {},")
    out.append("    }")
    out.append("}")
    out.append("")

    # ---- ParseBuildOptions ----
    body = extract_func_body(gen_src, "ParseBuildOptions")
    sw_start = body.index("switch key {")
    sw_end = find_balanced(body, sw_start + len("switch key "))
    switch_body = body[sw_start + len("switch key {"):sw_end]
    out.append("pub fn parse_build_options(key: view str, value: base.json.Value, mut all_options: BuildOptions) {")
    out.append("    if value is .Null { return }")
    out.append("    let canonical: str = key.to_owned()")
    out.append("    if build_name_map_get(key) is .Some(option) { canonical = option.name }")
    out.append("    match canonical {")
    for m in re.finditer(r'case "(\w+)":\s*\n\s*allOptions\.(\w+) = (\w+)\(value\)', switch_body):
        key, field, fn = m.groups()
        fnmap = {"ParseTristate": "parse_tristate", "parseNumber": "parse_number"}
        out.append(f"        \"{key}\" => {{ all_options.{snake(field)} = {fnmap[fn]}(value) }},")
    out.append("        _ => {},")
    out.append("    }")
    out.append("}")
    out.append("")

    # ---- invalidation functions ----
    def translate_condition(cond):
        c = " ".join(cond.split())
        if "oldOptions == newOptions" in c or "oldOptions == nil" in c:
            return None
        m = re.match(r"oldOptions\.(\w+) != newOptions\.(\w+)", c)
        if m:
            return f"a.{snake(m.group(1))} != b.{snake(m.group(2))}"
        m = re.match(r"oldOptions\.GetStrictOptionValue\(oldOptions\.(\w+)\) != newOptions\.GetStrictOptionValue\(newOptions\.(\w+)\)", c)
        if m:
            f = snake(m.group(1))
            return f"a.get_strict_option_value(a.{f}) != b.get_strict_option_value(b.{f})"
        m = re.match(r"\(oldOptions\.(\w+) == nil\) != \(newOptions\.(\w+) == nil\) \|\| !slices\.Equal\(oldOptions\.\w+, newOptions\.\w+\)", c)
        if m:
            f = snake(m.group(1))
            ftype = field_by_go[m.group(1)][1]
            helper = "opt_plugins_equal" if ftype == "[]PluginImport" else "opt_str_slices_equal"
            return f"!{helper}(a.{f}, b.{f})"
        if "GetPathsBasePath" in c:
            return 'a.get_paths_base_path("") != b.get_paths_base_path("")'
        if "Paths.EqualFunc" in c:
            return "!opt_paths_equal(a.paths, b.paths)"
        raise ValueError("unknown invalidation condition: " + c)

    def emit_affect(fn_go, fn_blood):
        body = extract_func_body(gen_src, fn_go)
        conds = []
        for m in re.finditer(r"if (.*?)\s*\{\s*return true\s*\}", body, re.S):
            t = translate_condition(m.group(1))
            if t is not None:
                conds.append(t)
        out.append(f"pub fn {fn_blood}(a: CompilerOptions, b: CompilerOptions) -> bool {{")
        for c in conds:
            out.append(f"    if {c} {{ return true }}")
        out.append("    false")
        out.append("}")
        out.append("")

    emit_affect("CompilerOptionsAffectSemanticDiagnostics", "compiler_options_affect_semantic_diagnostics")
    emit_affect("CompilerOptionsAffectDeclarationPath", "compiler_options_affect_declaration_path")
    emit_affect("CompilerOptionsAffectEmit", "compiler_options_affect_emit")

    # ---- ForEachCompilerOptionAffectingBuildInfo ----
    body = extract_func_body(gen_src, "ForEachCompilerOptionAffectingBuildInfo")
    out.append("pub fn for_each_compiler_option_affecting_build_info(options: CompilerOptions, visit: (CommandLineOption, base.json.Value) -> ()) {")
    for m in re.finditer(r'if options\.(\w+) != (.*?) \{\s*\n\s*fn\(CommandLineCompilerOptionsMap\.Get\("(\w+)"\), options\.(\w+)\)\s*\n\t\}', body):
        go_field, zero, opt_name, go_field2 = m.groups()
        f = snake(go_field)
        jname = field_by_go[go_field][2]
        ftype = field_by_go[go_field][1]
        kind = core_type_kind(ftype)
        if kind == "tristate":
            val = f".Bool(options.{f} is .TSTrue)"
            cond = f"options.{f} != .TSUnknown"
        elif kind == "str":
            val = f".Str(options.{f}.clone())"
            cond = f'options.{f} != ""'
        elif kind == "strlist":
            val = f"str_array_value(values)"
            cond = f"options.{f} is .Some(values)"
        elif kind == "plugins":
            val = "plugins_value(values)"
            cond = f"options.{f} is .Some(values)"
        elif kind == "paths":
            val = "paths_value(values)"
            cond = f"options.{f} is .Some(values)"
        elif kind == "intptr":
            val = "value"
            cond = f"options.{f} is .Some(value)"
        elif kind.startswith("enum:"):
            val = f".Number(options.{f}.value().to_f64())"
            cond = f"options.{f}.value() != 0"
        else:
            raise ValueError("foreach kind " + kind)
        out.append(f"    if {cond} {{")
        out.append(f'        if compiler_option_map_get("{jname}") is .Some(opt) {{ visit(opt, {val}) }}')
        out.append("    }")
    out.append("}")
    out.append("")

    # ---- mergeCompilerOptionFields ----
    body = extract_func_body(gen_src, "mergeCompilerOptionFields")
    out.append("pub fn merge_compiler_option_fields(mut target: CompilerOptions, source: CompilerOptions, explicit_null_fields: std.Set<str>) {")
    for m in re.finditer(r'if explicitNullFields\.Has\("(\w+)"\) \{\s*\n\s*targetOptions\.(\w+) = (.*?)\s*\n\t\} else if sourceOptions\.(\w+) != (.*?) \{\s*\n\s*targetOptions\.\w+ = sourceOptions\.(\w+)\s*\n\t\}', body):
        jname, go_field, zero, go_field2, zcond, go_field3 = m.groups()
        f = snake(go_field)
        ftype = field_by_go[go_field][1]
        kind = core_type_kind(ftype)
        if kind == "tristate":
            zero_b, copy_val = ".TSUnknown", f"source.{f}"
            cond = f"source.{f} != .TSUnknown"
        elif kind == "str":
            zero_b, copy_val = '""', f"source.{f}.clone()"
            cond = f'source.{f} != ""'
        elif kind in ("strlist", "plugins", "paths", "intptr"):
            zero_b, copy_val = ".None", f"source.{f}.clone()"
            cond = f"source.{f} is .Some(_)"
        elif kind.startswith("enum:"):
            etype = kind[len("enum:"):]
            zv = DEFAULT_ENUM_VARIANT[etype]
            zero_b, copy_val = zv, f"source.{f}"
            cond = f"source.{f}.value() != 0"
        else:
            raise ValueError("merge kind " + kind)
        out.append(f'    if explicit_null_fields.contains("{jname}") {{')
        out.append(f"        target.{f} = {zero_b}")
        out.append(f"    }} else if {cond} {{")
        out.append(f"        target.{f} = {copy_val}")
        out.append("    }")
    out.append("}")
    out.append("")

    # ---- serializeCompilerOptions ----
    sbody = extract_func_body(gen_src, "serializeCompilerOptions")
    set_keys = re.findall(r'result\.Set\("([^"]+)"', sbody)
    # preserve first occurrence order
    seen = set()
    keys = []
    for k in set_keys:
        if k not in seen:
            seen.add(k)
            keys.append(k)

    out.append("pub fn serialize_compiler_options(options: CompilerOptions, config_file_path: view str, case_sensitivity: base.path.CaseSensitivity) -> std.OrderedMap<str, base.json.Value> {")
    out.append("    let result = std.OrderedMap.new<str, base.json.Value>()")
    for key in keys:
        if key not in field_by_json:
            raise ValueError("serialize key without field: " + key)
        go_name, go_type, jname = field_by_json[key]
        f = snake(go_name)
        kind = core_type_kind(go_type)
        decl = decl_by_name.get(key)
        pk = path_kind(decl.get("PathKind", "CommandLineOptionPathKindNone")) if decl else ".None"
        is_rooted = pk in (".File", ".Directory", ".FileOrDirectory", ".ResolvedPathPattern")
        is_list_path = False
        if kind == "strlist":
            el = elements.get(key)
            if el:
                ep = path_kind(el.get("PathKind", "CommandLineOptionPathKindNone"))
                is_list_path = ep in (".File", ".Directory", ".FileOrDirectory", ".ResolvedPathPattern")
        if kind == "tristate":
            out.append(f'    if options.{f} is .TSTrue || options.{f} is .TSFalse {{ result.insert("{key}", .Bool(options.{f} is .TSTrue)) }}')
        elif kind == "str":
            if is_rooted:
                out.append(f'    if options.{f} != "" {{')
                out.append(f'        let value = serialize_compiler_option_path(options.{f}, config_file_path, case_sensitivity)')
                out.append(f'        result.insert("{key}", .Str(value))')
                out.append("    }")
            else:
                out.append(f'    if options.{f} != "" {{ result.insert("{key}", .Str(options.{f}.clone())) }}')
        elif kind.startswith("enum:"):
            etype = kind[len("enum:"):]
            out.append(f"    if options.{f}.value() != 0 {{")
            out.append(f"        let value = serialize_{snake(etype)}_enum(options.{f})")
            out.append(f'        if value != "" {{ result.insert("{key}", .Str(value)) }}')
            out.append("    }")
        elif kind == "strlist":
            out.append(f"    if options.{f} is .Some(values) {{")
            if go_name == "Lib":
                out.append(f'        result.insert("{key}", .Array(serialize_lib_list(values)))')
            elif is_list_path:
                out.append(f"        let out = Vec.new<base.json.Value>()")
                out.append("        for item in values {")
                out.append('            if item == "" { out.push(.Str("")) }')
                out.append("            else { out.push(.Str(serialize_compiler_option_path(item, config_file_path, case_sensitivity))) }")
                out.append("        }")
                out.append(f'        result.insert("{key}", .Array(out))')
            else:
                out.append(f'        result.insert("{key}", str_array_value(values))')
            out.append("    }")
        elif kind == "plugins":
            out.append(f'    if options.{f} is .Some(values) {{ result.insert("{key}", plugins_value(values)) }}')
        elif kind == "paths":
            out.append(f'    if options.{f} is .Some(values) {{ result.insert("{key}", paths_value(values)) }}')
        elif kind == "intptr":
            out.append(f'    if options.{f} is .Some(value) {{ result.insert("{key}", .Number(value.to_f64())) }}')
        else:
            raise ValueError("serialize kind " + kind)
    out.append("    result")
    out.append("}")
    out.append("")

    # serialize_compiler_option_enum per enum type
    for enum_type, rows in [(k, v) for k, v in [
        ("JsxEmit", other_maps["jsx"]),
        ("ModuleKind", other_maps["module"]),
        ("ModuleResolutionKind", other_maps["moduleResolution"]),
        ("ModuleDetectionKind", other_maps["moduleDetection"]),
        ("NewLineKind", other_maps["newLine"]),
        ("ScriptTarget", other_maps["target"]),
    ]]:
        # Go's serialize order differs from map order for some? It follows declarations's
        # generated order; use first alias per variant in map order (verified against Go).
        first = {}
        for key, variant in rows:
            if variant not in first:
                first[variant] = key
        out.append(f"pub fn serialize_{snake(enum_type)}_enum(v: {enum_type}) -> str {{")
        out.append("    match v {")
        # Use Go's exact order from serializeCompilerOptions generated function source
        # by emitting arms in the order of the Go function's comparison order.
        for variant, first_key in first.items():
            out.append(f"        .{variant} => \"{first_key}\",")
        out.append("        _ => \"\",")
        out.append("    }")
        out.append("}")
        out.append("")

    # helpers referenced by generated code
    out.append("pub fn str_array_value(values: [str]) -> base.json.Value {")
    out.append("    let out = Vec.new<base.json.Value>()")
    out.append("    for item in values { out.push(.Str(item.clone())) }")
    out.append("    .Array(out)")
    out.append("}")
    out.append("")
    out.append("pub fn plugins_value(values: [PluginImport]) -> base.json.Value {")
    out.append("    let out = Vec.new<base.json.Value>()")
    out.append("    for p in values {")
    out.append("        let obj = base.json.Object.new()")
    out.append('        obj.set("name", .Str(p.name.clone()))')
    out.append("        out.push(.Object(obj))")
    out.append("    }")
    out.append("    .Array(out)")
    out.append("}")
    out.append("")
    out.append("pub fn paths_value(paths: Paths) -> base.json.Value {")
    out.append("    let obj = base.json.Object.new()")
    out.append("    for entry in paths.entries() {")
    out.append("        let v: base.json.Value = match entry.1 {")
    out.append("            .Some(items) => str_array_value(items),")
    out.append("            .None => .Null,")
    out.append("        }")
    out.append("        obj.set(entry.0.clone(), v)")
    out.append("    }")
    out.append("    .Object(obj)")
    out.append("}")
    out.append("")
    out.append("pub fn serialize_lib_list(values: [str]) -> Vec<base.json.Value> {")
    out.append("    let out = Vec.new<base.json.Value>()")
    out.append("    for value in values {")
    out.append("        let name = lib_name_of(value)")
    out.append("        out.push(.Str(name))")
    out.append("    }")
    out.append("    out")
    out.append("}")
    out.append("")
    out.append("pub fn lib_name_of(value: view str) -> str {")
    out.append("    for i in 0..LIB_MAP.len() {")
    out.append("        if LIB_MAP[i].1 == value { return LIB_MAP[i].0.clone() }")
    out.append("    }")
    out.append("    value.to_owned()")
    out.append("}")
    out.append("")
    out.append("pub fn serialize_compiler_option_path(value: view str, config_file_path: view str, case_sensitivity: base.path.CaseSensitivity) -> str {")
    out.append("    match case_sensitivity.relative_path_from_file_to_path(config_file_path, value) {")
    out.append("        .Some(relative) => base.path.relative_path_as_module_specifier(relative),")
    out.append("        .None => value.to_owned(),")
    out.append("    }")
    out.append("}")
    out.append("")
    out.append("pub fn serialize_compiler_option_enum_list(values: [str], enum_kind: EnumMapKind) -> Vec<str> {")
    out.append("    let out = Vec.new<str>()")
    out.append("    for value in values {")
    out.append("        let name = first_key_for_value(enum_kind, value)")
    out.append("        out.push(if name != \"\" { name } else { value.clone() })")
    out.append("    }")
    out.append("    out")
    out.append("}")
    out.append("")
    out.append("fn first_key_for_value(kind: EnumMapKind, value: view str) -> str {")
    out.append("    for i in 0..enum_map_len(kind) {")
    out.append("        if enum_map_key(kind, i) == value { return enum_map_key(kind, i) }")
    out.append("    }")
    out.append("    \"\"")
    out.append("}")
    out.append("")

    (ROOT / "options/parse_gen.blood").write_text("\n".join(out))


if __name__ == "__main__":
    emit_parse_gen()
