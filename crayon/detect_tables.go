package crayon

// detectIdx locates an entry in a packed lowercase key string and maps it to
// its Language index in languages.
type detectIdx struct {
	off  uint16
	n    uint8
	lang uint8
}

const detectFileBlob = ".babelrc.bash_profile.bashrc.dockerignore.editorconfig.env.env.example.env.local.envrc.eslintrc" +
	".gitattributes.gitconfig.gitignore.gitmodules.prettierrc.profile.swcrc.vimrc.zprofile.zshrc" +
	"brewfilebuildbuild.bazelcargo.lockcmakelists.txtcontainerfiledockerfilefastfilegemfile" +
	"gnumakefilejenkinsfilejustfilemakefilenginx.confpodfilerakefilesconscriptsconstructvagrantfile" +
	"vimrcworkspaceworkspace.bazel"

var detectFileTab = [42]detectIdx{
	{0, 8, 19}, {8, 13, 13}, {21, 7, 13}, {28, 13, 13},
	{41, 13, 51}, {54, 4, 13}, {58, 12, 13}, {70, 10, 13},
	{80, 6, 13}, {86, 9, 19}, {95, 14, 13}, {109, 10, 51},
	{119, 10, 13}, {129, 11, 51}, {140, 11, 19}, {151, 8, 13},
	{159, 6, 19}, {165, 6, 63}, {171, 9, 13}, {180, 6, 13},
	{186, 8, 10}, {194, 5, 2}, {199, 11, 2}, {210, 10, 21},
	{220, 14, 16}, {234, 13, 14}, {247, 10, 14}, {257, 8, 10},
	{265, 7, 10}, {272, 11, 15}, {283, 11, 32}, {294, 8, 15},
	{302, 8, 15}, {310, 10, 68}, {320, 7, 10}, {327, 8, 10},
	{335, 10, 2}, {345, 10, 2}, {355, 11, 10}, {366, 5, 63},
	{371, 9, 2}, {380, 15, 2},
}

const detectExtBlob = ".adoc.asciidoc.asm.astro.awk.bas.bash.bat.bazel.bzl.c.cc.cfg.cjs.clj.cljc.cljs.cls.cmake.cmd" +
	".comp.conf.cpp.cppm.cr.cs.csproj.css.csx.cts.cu.cue.cuh.cxx.d.dart.di.diff.dockerfile.dpr.edn" +
	".eex.ejs.el.elm.erb.erl.ex.exp.exs.f.f03.f08.f90.f95.fish.for.frag.fs.fsi.fsx.fx.fxh.gd.gemspec" +
	".geom.gleam.glsl.go.gql.gradle.graphql.groovy.gvy.h.handlebars.hbs.hcl.heex.hh.hlsl.hlsli.hpp" +
	".hrl.hs.htm.html.hxx.ini.inl.ino.itcl.ixx.j2.java.jinja.jinja2.jl.js.json.json5.jsonc.jsonl" +
	".jsonnet.jsx.just.kdl.ksh.kt.kts.leex.less.lhs.libsonnet.liquid.lisp.ll.lpr.lua.luau.m.mak" +
	".markdown.md.mdown.mdx.mermaid.mjs.mk.ml.mli.mm.mmd.mojo.mts.mustache.nasm.ndjson.nim.nimble" +
	".nims.nix.njk.nomad.nu.odin.p6.pas.patch.php.phtml.pl.pl6.plist.pm.pm6.pp.prisma.properties" +
	".proto.ps1.psd1.psm1.psql.purs.py.pyi.pyw.r.rake.raku.rakumod.rb.rego.rs.rss.rst.s.sass.sc.scala" +
	".scm.scss.sh.sol.sql.star.sty.sv.svelte.svg.svh.swift.t.tcl.tesc.tese.tex.tf.tfvars.thrift.tk" +
	".tofu.toml.ts.tsx.twig.typ.v.vb.vbs.vert.vh.vhd.vhdl.vim.vue.wast.wat.webmanifest.wgsl.xaml" +
	".xhtml.xml.xsd.xsl.yaml.yml.zig.zsh.🔥"

var detectExtTab = [231]detectIdx{
	{0, 5, 77}, {5, 9, 77}, {14, 4, 45}, {18, 6, 69},
	{24, 4, 60}, {28, 4, 99}, {32, 5, 13}, {37, 4, 62},
	{41, 6, 2}, {47, 4, 2}, {51, 2, 6}, {53, 3, 7},
	{56, 4, 51}, {60, 4, 3}, {64, 4, 39}, {68, 5, 39},
	{73, 5, 39}, {78, 4, 58}, {82, 6, 16}, {88, 4, 62},
	{92, 5, 85}, {97, 5, 51}, {102, 4, 7}, {106, 5, 7},
	{111, 3, 54}, {114, 3, 9}, {117, 7, 26}, {124, 4, 25},
	{128, 4, 9}, {132, 4, 4}, {136, 3, 56}, {139, 4, 89},
	{143, 4, 56}, {147, 4, 7}, {151, 2, 52}, {153, 5, 31},
	{158, 3, 52}, {161, 5, 75}, {166, 11, 14}, {177, 4, 98},
	{181, 4, 39}, {185, 4, 34}, {189, 4, 73}, {193, 3, 64},
	{196, 4, 37}, {200, 4, 72}, {204, 4, 35}, {208, 3, 33},
	{211, 4, 61}, {215, 4, 33}, {219, 2, 57}, {221, 4, 57},
	{225, 4, 57}, {229, 4, 57}, {233, 4, 57}, {237, 5, 13},
	{242, 4, 57}, {246, 5, 85}, {251, 3, 65}, {254, 4, 65},
	{258, 4, 65}, {262, 3, 87}, {265, 4, 87}, {269, 3, 84},
	{272, 8, 10}, {280, 5, 85}, {285, 6, 80}, {291, 5, 85},
	{296, 3, 0}, {299, 4, 48}, {303, 7, 32}, {310, 8, 48},
	{318, 7, 32}, {325, 4, 32}, {329, 2, 6}, {331, 11, 71},
	{342, 4, 71}, {346, 4, 49}, {350, 5, 34}, {355, 3, 7},
	{358, 5, 87}, {363, 6, 87}, {369, 4, 7}, {373, 4, 35},
	{377, 3, 36}, {380, 4, 22}, {384, 5, 22}, {389, 4, 7},
	{393, 4, 51}, {397, 4, 7}, {401, 4, 7}, {405, 5, 61},
	{410, 4, 7}, {414, 3, 70}, {417, 5, 8}, {422, 6, 70},
	{428, 7, 70}, {435, 3, 42}, {438, 3, 3}, {441, 5, 19},
	{446, 6, 19}, {452, 6, 19}, {458, 6, 19}, {464, 8, 91},
	{472, 4, 3}, {476, 5, 15}, {481, 4, 92}, {485, 4, 13},
	{489, 3, 28}, {492, 4, 28}, {496, 5, 34}, {501, 5, 25},
	{506, 4, 36}, {510, 10, 91}, {520, 7, 74}, {527, 5, 64},
	{532, 3, 97}, {535, 4, 98}, {539, 4, 17}, {543, 5, 83},
	{548, 2, 55}, {550, 4, 15}, {554, 9, 27}, {563, 3, 27},
	{566, 6, 27}, {572, 4, 27}, {576, 8, 79}, {584, 4, 3},
	{588, 3, 15}, {591, 3, 38}, {594, 4, 38}, {598, 3, 55},
	{601, 4, 79}, {605, 5, 82}, {610, 4, 4}, {614, 9, 71},
	{623, 5, 45}, {628, 7, 19}, {635, 4, 53}, {639, 7, 53},
	{646, 5, 53}, {651, 4, 50}, {655, 4, 70}, {659, 6, 49},
	{665, 3, 93}, {668, 5, 81}, {673, 3, 67}, {676, 4, 98},
	{680, 6, 75}, {686, 4, 12}, {690, 6, 12}, {696, 3, 43},
	{699, 4, 67}, {703, 6, 26}, {709, 3, 43}, {712, 4, 67},
	{716, 3, 98}, {719, 7, 88}, {726, 11, 51}, {737, 6, 47},
	{743, 4, 44}, {747, 5, 44}, {752, 5, 44}, {757, 5, 18},
	{762, 5, 66}, {767, 3, 2}, {770, 4, 2}, {774, 4, 2},
	{778, 2, 41}, {780, 5, 10}, {785, 5, 67}, {790, 8, 67},
	{798, 3, 10}, {801, 5, 90}, {806, 3, 1}, {809, 4, 26},
	{813, 4, 76}, {817, 2, 45}, {819, 5, 25}, {824, 3, 30},
	{827, 6, 30}, {833, 4, 64}, {837, 5, 25}, {842, 3, 13},
	{845, 4, 46}, {849, 4, 18}, {853, 5, 2}, {858, 4, 58},
	{862, 3, 59}, {865, 7, 24}, {872, 4, 26}, {876, 4, 59},
	{880, 6, 29}, {886, 2, 43}, {888, 4, 61}, {892, 5, 85},
	{897, 5, 85}, {902, 4, 58}, {906, 3, 49}, {909, 7, 49},
	{916, 7, 94}, {923, 3, 61}, {926, 5, 49}, {931, 5, 21},
	{936, 3, 4}, {939, 4, 5}, {943, 5, 70}, {948, 4, 78},
	{952, 2, 59}, {954, 3, 99}, {957, 4, 99}, {961, 5, 85},
	{966, 3, 59}, {969, 4, 95}, {973, 5, 95}, {978, 4, 63},
	{982, 4, 23}, {986, 5, 96}, {991, 4, 96}, {995, 12, 19},
	{1007, 5, 86}, {1012, 5, 26}, {1017, 6, 22}, {1023, 4, 26},
	{1027, 4, 26}, {1031, 4, 26}, {1035, 5, 20}, {1040, 4, 20},
	{1044, 4, 40}, {1048, 4, 13}, {1052, 5, 82},
}

const fenceTagBlob = "adocasciidocasmastroawkbashbatbatchcc#c++cccfgcjsclcljcljsclojurecmakecmdcompconfconsole" +
	"containerfilecppcrcrystalcscsharpcssctscucudacuecuhcxxddartdelphididiffdockerdockerfiledosdotenv" +
	"editorconfigedneexejselelispelixirelmemacs-lispenverberlerlangexexsf#f90f95fishfortranfragfs" +
	"fsharpfxgdgdscriptgeomgitconfiggitignoregleamglslgogolanggqlgradlegraphqlgroovyhhandlebars" +
	"haskellhbshclheexhlslhpphshtmhtmlinij2javajavascriptjinjajinja2jljsjsonjson5jsoncjsonljsonnetjsx" +
	"juliajustjustfilekdlkotlinkshktktslatexleexlesslibsonnetliquidlispllllvmlualuaumakemakefile" +
	"markdownmdmdxmermaidmjsmkmlmmdmojomtsmustachemysqlnasmndjsonnginxnimnixnjknununjucksnushellobjc" +
	"objective-cobjectivecocamlodinp6paspascalpatchperlperl6phpphp-htmlphtmlplpostgrespostgresql" +
	"powershellprismapropertiesprotoprotobufps1purescriptpurspwshpypy3pythonpython3rrakerakurbrego" +
	"restructuredtextrsrstrubyrustsassscalaschemescmscssshshellsolsoliditysqlsqlitestarlarksvsvelte" +
	"svgsvhswiftsystemverilogtclterraformtextfthrifttofutomltstsxtwigtyptypescripttypstvbvb.netvba" +
	"vbnetvbsverilogvertvhdvhdlvimvimscriptvisualbasicvuewasmwastwatwgslxmlyamlymlzigzsh"

var fenceTagTab = [241]detectIdx{
	{0, 4, 77}, {4, 8, 77}, {12, 3, 45}, {15, 5, 69},
	{20, 3, 60}, {23, 4, 13}, {27, 3, 62}, {30, 5, 62},
	{35, 1, 6}, {36, 2, 9}, {38, 3, 7}, {41, 2, 7},
	{43, 3, 51}, {46, 3, 3}, {49, 2, 64}, {51, 3, 39},
	{54, 4, 39}, {58, 7, 39}, {65, 5, 16}, {70, 3, 62},
	{73, 4, 85}, {77, 4, 51}, {81, 7, 13}, {88, 13, 14},
	{101, 3, 7}, {104, 2, 54}, {106, 7, 54}, {113, 2, 9},
	{115, 6, 9}, {121, 3, 25}, {124, 3, 4}, {127, 2, 56},
	{129, 4, 56}, {133, 3, 89}, {136, 3, 56}, {139, 3, 7},
	{142, 1, 52}, {143, 4, 31}, {147, 6, 98}, {153, 2, 52},
	{155, 4, 75}, {159, 6, 14}, {165, 10, 14}, {175, 3, 62},
	{178, 6, 13}, {184, 12, 51}, {196, 3, 39}, {199, 3, 34},
	{202, 3, 73}, {205, 2, 64}, {207, 5, 64}, {212, 6, 33},
	{218, 3, 37}, {221, 10, 64}, {231, 3, 13}, {234, 3, 72},
	{237, 3, 35}, {240, 6, 35}, {246, 2, 33}, {248, 3, 33},
	{251, 2, 65}, {253, 3, 57}, {256, 3, 57}, {259, 4, 13},
	{263, 7, 57}, {270, 4, 85}, {274, 2, 65}, {276, 6, 65},
	{282, 2, 87}, {284, 2, 84}, {286, 8, 84}, {294, 4, 85},
	{298, 9, 51}, {307, 9, 13}, {316, 5, 80}, {321, 4, 85},
	{325, 2, 0}, {327, 6, 0}, {333, 3, 48}, {336, 6, 32},
	{342, 7, 48}, {349, 6, 32}, {355, 1, 6}, {356, 10, 71},
	{366, 7, 36}, {373, 3, 71}, {376, 3, 49}, {379, 4, 34},
	{383, 4, 87}, {387, 3, 7}, {390, 2, 36}, {392, 3, 22},
	{395, 4, 22}, {399, 3, 51}, {402, 2, 70}, {404, 4, 8},
	{408, 10, 3}, {418, 5, 70}, {423, 6, 70}, {429, 2, 42},
	{431, 2, 3}, {433, 4, 19}, {437, 5, 19}, {442, 5, 19},
	{447, 5, 19}, {452, 7, 91}, {459, 3, 3}, {462, 5, 42},
	{467, 4, 15}, {471, 8, 15}, {479, 3, 92}, {482, 6, 28},
	{488, 3, 13}, {491, 2, 28}, {493, 3, 28}, {496, 5, 58},
	{501, 4, 34}, {505, 4, 25}, {509, 9, 91}, {518, 6, 74},
	{524, 4, 64}, {528, 2, 97}, {530, 4, 97}, {534, 3, 17},
	{537, 4, 83}, {541, 4, 15}, {545, 8, 15}, {553, 8, 27},
	{561, 2, 27}, {563, 3, 27}, {566, 7, 79}, {573, 3, 3},
	{576, 2, 15}, {578, 2, 38}, {580, 3, 79}, {583, 4, 82},
	{587, 3, 4}, {590, 8, 71}, {598, 5, 18}, {603, 4, 45},
	{607, 6, 19}, {613, 5, 68}, {618, 3, 53}, {621, 3, 50},
	{624, 3, 70}, {627, 2, 93}, {629, 8, 70}, {637, 7, 93},
	{644, 4, 55}, {648, 11, 55}, {659, 10, 55}, {669, 5, 38},
	{674, 4, 81}, {678, 2, 67}, {680, 3, 98}, {683, 6, 98},
	{689, 5, 75}, {694, 4, 43}, {698, 5, 67}, {703, 3, 11},
	{706, 8, 12}, {714, 5, 12}, {719, 2, 43}, {721, 8, 18},
	{729, 10, 18}, {739, 10, 44}, {749, 6, 88}, {755, 10, 51},
	{765, 5, 47}, {770, 8, 47}, {778, 3, 44}, {781, 10, 66},
	{791, 4, 66}, {795, 4, 44}, {799, 2, 2}, {801, 3, 2},
	{804, 6, 2}, {810, 7, 2}, {817, 1, 41}, {818, 4, 10},
	{822, 4, 67}, {826, 2, 10}, {828, 4, 90}, {832, 16, 76},
	{848, 2, 1}, {850, 3, 76}, {853, 4, 10}, {857, 4, 1},
	{861, 4, 25}, {865, 5, 30}, {870, 6, 64}, {876, 3, 64},
	{879, 4, 25}, {883, 2, 13}, {885, 5, 13}, {890, 3, 46},
	{893, 8, 46}, {901, 3, 18}, {904, 6, 18}, {910, 8, 2},
	{918, 2, 59}, {920, 6, 24}, {926, 3, 26}, {929, 3, 59},
	{932, 5, 29}, {937, 13, 59}, {950, 3, 61}, {953, 9, 49},
	{962, 3, 58}, {965, 2, 49}, {967, 6, 94}, {973, 4, 49},
	{977, 4, 21}, {981, 2, 4}, {983, 3, 5}, {986, 4, 70},
	{990, 3, 78}, {993, 10, 4}, {1003, 5, 78}, {1008, 2, 99},
	{1010, 6, 99}, {1016, 3, 99}, {1019, 5, 99}, {1024, 3, 99},
	{1027, 7, 59}, {1034, 4, 85}, {1038, 3, 95}, {1041, 4, 95},
	{1045, 3, 63}, {1048, 9, 63}, {1057, 11, 99}, {1068, 3, 23},
	{1071, 4, 96}, {1075, 4, 96}, {1079, 3, 96}, {1082, 4, 86},
	{1086, 3, 26}, {1089, 4, 20}, {1093, 3, 20}, {1096, 3, 40},
	{1099, 3, 13},
}

func cmpFoldASCII(lowerCand, key string) int {
	n := min(len(lowerCand), len(key))
	for i := range n {
		cb := key[i]
		if cb-'A' < 26 {
			cb += 'a' - 'A'
		}
		if ca := lowerCand[i]; ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
	}
	if len(lowerCand) < len(key) {
		return -1
	}
	if len(lowerCand) > len(key) {
		return 1
	}
	return 0
}

func lookupSortedDetect(blob string, tab []detectIdx, key string) *Language {
	lo, hi := 0, len(tab)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		e := tab[mid]
		cand := blob[e.off : e.off+uint16(e.n)]
		cmp := cmpFoldASCII(cand, key)
		if cmp < 0 {
			lo = mid + 1
		} else if cmp > 0 {
			hi = mid
		} else {
			return languages[e.lang]
		}
	}
	return nil
}
