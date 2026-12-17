package crayon

// extFilesBlob packs every language's extension/filename mapping separated by
// NUL bytes. Keeping it out of the Language structs avoids a string header per
// language while still returning the exact values from Extensions/Filenames.
const extFilesBlob = "" +
	".dockerfile|Dockerfile Containerfile\x00" +
	".cmake|CMakeLists.txt\x00" +
	".mk .mak|Makefile GNUmakefile\x00" +
	".sql .psql\x00" +
	".json .jsonc .jsonl .ndjson .webmanifest|.eslintrc .prettierrc .babelrc .swcrc\x00" +
	".yml .yaml\x00" +
	".toml|Cargo.lock\x00" +
	".tf .tfvars .hcl .nomad .tofu\x00" +
	".proto\x00" +
	".nix\x00" +
	".graphql .gql\x00" +
	".md .markdown .mdown .mdx\x00" +
	".ini .cfg .conf\x00" +
	".tex .sty .cls\x00" +
	"|nginx.conf\x00" +
	".diff .patch\x00" +
	".rst\x00" +
	".adoc .asciidoc\x00" +
	".typ\x00" +
	".mmd .mermaid\x00" +
	".prisma\x00" +
	".cue\x00" +
	".rego\x00" +
	".jsonnet .libsonnet\x00" +
	".kdl\x00" +
	".thrift\x00" +
	".mlx\x00" +
	".fish\x00" +
	".just|Justfile .justfile\x00" +
	".properties\x00" +
	".json5\x00" +
	".scss\x00" +
	".less\x00" +
	".star .bzl .bazel|BUILD BUILD.bazel WORKSPACE WORKSPACE.bazel\x00" +
	"|go.mod go.work\x00" +
	"|COMMIT_EDITMSG MERGE_MSG SQUASH_MSG\x00" +
	".gitconfig .gitmodules|.gitconfig .gitmodules\x00" +
	"|.gitignore .gitattributes .dockerignore\x00" +
	"|ssh_config sshd_config\x00" +
	"|.editorconfig\x00" +
	"|requirements.txt constraints.txt\x00" +
	".csv .tsv\x00" +
	".http .rest\x00" +
	".hurl\x00" +
	".jq\x00" +
	".promql\x00" +
	".rq .sparql\x00" +
	".ttl\x00" +
	".bicep .bicepparam\x00" +
	".caddy|Caddyfile\x00" +
	"|meson.build meson_options.txt\x00" +
	".ninja|build.ninja\x00" +
	"|Earthfile\x00" +
	".gn .gni\x00" +
	".capnp\x00" +
	".textproto .txtpb .pbtxt\x00" +
	".ron\x00" +
	".pkl\x00" +
	".dhall\x00" +
	".ncl\x00" +
	".ada .adb .ads\x00" +
	".cob .cbl .cpy\x00" +
	".fth .4th .forth\x00" +
	".pro .prolog\x00" +
	".scm .ss .sld\x00" +
	".rkt .rktl\x00" +
	".fnl\x00" +
	".janet\x00" +
	".ha\x00" +
	".cairo\x00" +
	".move\x00" +
	".hack .hhi\x00" +
	".hx .hxml\x00" +
	".res .resi\x00" +
	".vala .vapi\x00" +
	".py .pyi .pyw|SConstruct SConscript\x00" +
	".java\x00" +
	".cs .csx\x00" +
	".rb .rake .gemspec|Gemfile Rakefile Vagrantfile Podfile Fastfile Brewfile\x00" +
	".sh .bash .zsh .ksh|.env .env.example .env.local .envrc .bashrc .bash_profile .zshrc .zprofile .profile\x00" +
	".lua\x00" +
	".kt .kts\x00" +
	".swift\x00" +
	".scala .sc\x00" +
	".dart\x00" +
	".ex .exs\x00" +
	".eex .heex .leex\x00" +
	".erl .hrl\x00" +
	".hs .lhs\x00" +
	".elm\x00" +
	".ml .mli\x00" +
	".clj .cljs .cljc .edn\x00" +
	".r\x00" +
	".jl\x00" +
	".pl .pm .t\x00" +
	".ps1 .psm1 .psd1\x00" +
	".groovy .gradle .gvy|Jenkinsfile\x00" +
	".awk\x00" +
	".tcl .tk .exp .itcl\x00" +
	".bat .cmd\x00" +
	".vim|.vimrc vimrc\x00" +
	".lisp .el\x00" +
	".fs .fsi .fsx\x00" +
	".purs\x00" +
	".raku .rakumod .p6 .pl6 .pm6\x00" +
	".luau\x00" +
	".gd\x00" +
	".nu\x00" +
	".vb .vbs .bas\x00" +
	".go\x00" +
	".rs\x00" +
	".c .h\x00" +
	".cc .cpp .cxx .hpp .hh .hxx .ino .cppm .ixx .inl\x00" +
	".zig\x00" +
	".s .asm .nasm\x00" +
	".sol\x00" +
	".d .di\x00" +
	".nim .nims .nimble\x00" +
	".cr\x00" +
	".m .mm\x00" +
	".cu .cuh\x00" +
	".f .f90 .f95 .f03 .f08 .for\x00" +
	".v .sv .svh .vh\x00" +
	".gleam\x00" +
	".odin\x00" +
	".mojo .\xf0\x9f\x94\xa5\x00" +
	".glsl .vert .frag .geom .tesc .tese .comp\x00" +
	".wgsl\x00" +
	".hlsl .hlsli .fx .fxh\x00" +
	".vhd .vhdl\x00" +
	".wat .wast\x00" +
	".ll\x00" +
	".pas .pp .dpr .lpr\x00" +
	".js .jsx .mjs .cjs\x00" +
	".ts .mts .cts\x00" +
	".tsx\x00" +
	".php .phtml\x00" +
	".html .htm .xhtml\x00" +
	".vue\x00" +
	".svelte\x00" +
	".css .sass\x00" +
	".xml .plist .svg .xsd .xsl .rss .csproj .xaml\x00" +
	".astro\x00" +
	".jinja .jinja2 .j2 .njk .twig\x00" +
	".hbs .handlebars .mustache\x00" +
	".erb\x00" +
	".ejs\x00" +
	".liquid\x00"

// extFilesOff holds the start offset of each entry in extFilesBlob, followed
// by the blob length as a sentinel. Entry i is
// extFilesBlob[extFilesOff[i] : extFilesOff[i+1]-1], excluding the NUL byte.
var extFilesOff = [...]uint16{
	0, 37, 59, 89, 100, 179, 190, 207, 237, 244, 249, 263, 289, 305, 320, 332,
	345, 350, 366, 371, 385, 393, 398, 404, 424, 429, 437, 442, 448, 473, 485, 492,
	498, 504, 566, 582, 619, 665, 706, 730, 745, 779, 789, 801, 807, 811, 819, 831,
	836, 855, 872, 903, 922, 933, 942, 949, 974, 979, 984, 991, 996, 1011, 1026, 1043,
	1056, 1070, 1081, 1086, 1093, 1097, 1104, 1110, 1121, 1131, 1142, 1154, 1190, 1196, 1205, 1279,
	1383, 1388, 1397, 1404, 1415, 1421, 1430, 1447, 1457, 1466, 1471, 1480, 1502, 1505, 1509, 1520,
	1537, 1570, 1575, 1595, 1605, 1623, 1633, 1647, 1653, 1682, 1688, 1692, 1696, 1710, 1714, 1718,
	1724, 1773, 1778, 1792, 1797, 1804, 1823, 1827, 1834, 1843, 1871, 1887, 1894, 1900, 1912, 1954,
	1960, 1982, 1993, 2004, 2008, 2027, 2046, 2060, 2065, 2077, 2095, 2100, 2108, 2119, 2165, 2172,
	2202, 2229, 2234, 2239, 2247,
}

// extFilesStr returns l's extension/filename specification, or "" if l is nil
// or has none.
func (l *Language) extFilesStr() string {
	if l == nil || l.extIdx == 0 {
		return ""
	}
	i := int(l.extIdx) - 1
	return extFilesBlob[extFilesOff[i] : extFilesOff[i+1]-1]
}
