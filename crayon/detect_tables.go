package crayon

// detectIdx locates an entry in a packed lowercase key string and maps it to
// its Language index in languages.
type detectIdx struct {
	off  uint16
	n    uint8
	lang uint8
}

const detectFileBlob = ".babelrc.bash_profile.bashrc.dockerignore.editorconfig.env.env.example.env.local.envrc.eslintrc" +
	".gitattributes.gitconfig.gitignore.gitmodules.justfile.prettierrc.profile.swcrc.vimrc.zprofile" +
	".zshrcbrewfilebuildbuild.bazelbuild.ninjacaddyfilecargo.lockcmakelists.txtcommit_editmsg" +
	"constraints.txtcontainerfiledockerfileearthfilefastfilegemfilegnumakefilego.modgo.work" +
	"jenkinsfilejustfilemakefilemerge_msgmeson.buildmeson_options.txtnginx.confpodfilerakefile" +
	"requirements.txtsconscriptsconstructsquash_msgssh_configsshd_configvagrantfilevimrcworkspace" +
	"workspace.bazel"

var detectFileTab = [57]detectIdx{
	{0, 8, 19}, {8, 13, 13}, {21, 7, 13}, {28, 13, 112},
	{41, 13, 114}, {54, 4, 13}, {58, 12, 13}, {70, 10, 13},
	{80, 6, 13}, {86, 9, 19}, {95, 14, 112}, {109, 10, 111},
	{119, 10, 112}, {129, 11, 111}, {140, 9, 103}, {149, 11, 19},
	{160, 8, 13}, {168, 6, 19}, {174, 6, 63}, {180, 9, 13},
	{189, 6, 13}, {195, 8, 10}, {203, 5, 108}, {208, 11, 108},
	{219, 11, 126}, {230, 9, 124}, {239, 10, 21}, {249, 14, 16},
	{263, 14, 110}, {277, 15, 115}, {292, 13, 14}, {305, 10, 14},
	{315, 9, 127}, {324, 8, 10}, {332, 7, 10}, {339, 11, 15},
	{350, 6, 109}, {356, 7, 109}, {363, 11, 32}, {374, 8, 103},
	{382, 8, 15}, {390, 9, 110}, {399, 11, 125}, {410, 17, 125},
	{427, 10, 68}, {437, 7, 10}, {444, 8, 10}, {452, 16, 115},
	{468, 10, 2}, {478, 10, 2}, {488, 10, 110}, {498, 10, 113},
	{508, 11, 113}, {519, 11, 10}, {530, 5, 63}, {535, 9, 108},
	{544, 15, 108},
}

const detectExtBlob = ".4th.ada.adb.adoc.ads.asciidoc.asm.astro.awk.bas.bash.bat.bazel.bicep.bicepparam.bzl.c.caddy" +
	".cairo.capnp.cbl.cc.cfg.cjs.clj.cljc.cljs.cls.cmake.cmd.cob.comp.conf.cpp.cppm.cpy.cr.cs.csproj" +
	".css.csv.csx.cts.cu.cue.cuh.cxx.d.dart.dhall.di.diff.dockerfile.dpr.edn.eex.ejs.el.elm.erb.erl" +
	".ex.exp.exs.f.f03.f08.f90.f95.fish.fnl.for.forth.frag.fs.fsi.fsx.fth.fx.fxh.gd.gemspec.geom" +
	".gleam.glsl.gn.gni.go.gql.gradle.graphql.groovy.gvy.h.ha.hack.handlebars.hbs.hcl.heex.hh.hhi" +
	".hlsl.hlsli.hpp.hrl.hs.htm.html.http.hurl.hx.hxml.hxx.ini.inl.ino.itcl.ixx.j2.janet.java.jinja" +
	".jinja2.jl.jq.js.json.json5.jsonc.jsonl.jsonnet.jsx.just.kdl.ksh.kt.kts.leex.less.lhs.libsonnet" +
	".liquid.lisp.ll.lpr.lua.luau.m.mak.markdown.md.mdown.mdx.mermaid.mjs.mk.ml.mli.mlx.mm.mmd.mojo" +
	".move.mts.mustache.nasm.ncl.ndjson.nim.nimble.nims.ninja.nix.njk.nomad.nu.odin.p6.pas.patch" +
	".pbtxt.php.phtml.pkl.pl.pl6.plist.pm.pm6.pp.prisma.pro.prolog.promql.properties.proto.ps1.psd1" +
	".psm1.psql.purs.py.pyi.pyw.r.rake.raku.rakumod.rb.rego.res.resi.rest.rkt.rktl.ron.rq.rs.rss.rst" +
	".s.sass.sc.scala.scm.scss.sh.sld.sol.sparql.sql.ss.star.sty.sv.svelte.svg.svh.swift.t.tcl.tesc" +
	".tese.tex.textproto.tf.tfvars.thrift.tk.tofu.toml.ts.tsv.tsx.ttl.twig.txtpb.typ.v.vala.vapi.vb" +
	".vbs.vert.vh.vhd.vhdl.vim.vue.wast.wat.webmanifest.wgsl.xaml.xhtml.xml.xsd.xsl.yaml.yml.zig.zsh" +
	".🔥"

var detectExtTab = [284]detectIdx{
	{0, 4, 137}, {4, 4, 135}, {8, 4, 135}, {12, 5, 77},
	{17, 4, 135}, {21, 9, 77}, {30, 4, 45}, {34, 6, 69},
	{40, 4, 60}, {44, 4, 99}, {48, 5, 13}, {53, 4, 62},
	{57, 6, 108}, {63, 6, 123}, {69, 11, 123}, {80, 4, 108},
	{84, 2, 6}, {86, 6, 124}, {92, 6, 144}, {98, 6, 129},
	{104, 4, 136}, {108, 3, 7}, {111, 4, 51}, {115, 4, 3},
	{119, 4, 39}, {123, 5, 39}, {128, 5, 39}, {133, 4, 58},
	{137, 6, 16}, {143, 4, 62}, {147, 4, 136}, {151, 5, 85},
	{156, 5, 51}, {161, 4, 7}, {165, 5, 7}, {170, 4, 136},
	{174, 3, 54}, {177, 3, 9}, {180, 7, 26}, {187, 4, 25},
	{191, 4, 116}, {195, 4, 9}, {199, 4, 4}, {203, 3, 56},
	{206, 4, 89}, {210, 4, 56}, {214, 4, 7}, {218, 2, 52},
	{220, 5, 31}, {225, 6, 133}, {231, 3, 52}, {234, 5, 75},
	{239, 11, 14}, {250, 4, 98}, {254, 4, 39}, {258, 4, 34},
	{262, 4, 73}, {266, 3, 64}, {269, 4, 37}, {273, 4, 72},
	{277, 4, 35}, {281, 3, 33}, {284, 4, 61}, {288, 4, 33},
	{292, 2, 57}, {294, 4, 57}, {298, 4, 57}, {302, 4, 57},
	{306, 4, 57}, {310, 5, 102}, {315, 4, 141}, {319, 4, 57},
	{323, 6, 137}, {329, 5, 85}, {334, 3, 65}, {337, 4, 65},
	{341, 4, 65}, {345, 4, 137}, {349, 3, 87}, {352, 4, 87},
	{356, 3, 84}, {359, 8, 10}, {367, 5, 85}, {372, 6, 80},
	{378, 5, 85}, {383, 3, 128}, {386, 4, 128}, {390, 3, 0},
	{393, 4, 48}, {397, 7, 32}, {404, 8, 48}, {412, 7, 32},
	{419, 4, 32}, {423, 2, 6}, {425, 3, 143}, {428, 5, 146},
	{433, 11, 71}, {444, 4, 71}, {448, 4, 49}, {452, 5, 34},
	{457, 3, 7}, {460, 4, 146}, {464, 5, 87}, {469, 6, 87},
	{475, 4, 7}, {479, 4, 35}, {483, 3, 36}, {486, 4, 22},
	{490, 5, 22}, {495, 5, 117}, {500, 5, 118}, {505, 3, 147},
	{508, 5, 147}, {513, 4, 7}, {517, 4, 51}, {521, 4, 7},
	{525, 4, 7}, {529, 5, 61}, {534, 4, 7}, {538, 3, 70},
	{541, 6, 142}, {547, 5, 8}, {552, 6, 70}, {558, 7, 70},
	{565, 3, 42}, {568, 3, 119}, {571, 3, 3}, {574, 5, 19},
	{579, 6, 105}, {585, 6, 19}, {591, 6, 19}, {597, 8, 91},
	{605, 4, 3}, {609, 5, 103}, {614, 4, 92}, {618, 4, 13},
	{622, 3, 28}, {625, 4, 28}, {629, 5, 34}, {634, 5, 107},
	{639, 4, 36}, {643, 10, 91}, {653, 7, 74}, {660, 5, 64},
	{665, 3, 97}, {668, 4, 98}, {672, 4, 17}, {676, 5, 83},
	{681, 2, 55}, {683, 4, 15}, {687, 9, 27}, {696, 3, 27},
	{699, 6, 27}, {705, 4, 27}, {709, 8, 79}, {717, 4, 3},
	{721, 3, 15}, {724, 3, 38}, {727, 4, 38}, {731, 4, 100},
	{735, 3, 55}, {738, 4, 79}, {742, 5, 82}, {747, 5, 145},
	{752, 4, 4}, {756, 9, 71}, {765, 5, 45}, {770, 4, 134},
	{774, 7, 19}, {781, 4, 53}, {785, 7, 53}, {792, 5, 53},
	{797, 6, 126}, {803, 4, 50}, {807, 4, 70}, {811, 6, 49},
	{817, 3, 93}, {820, 5, 81}, {825, 3, 67}, {828, 4, 98},
	{832, 6, 75}, {838, 6, 130}, {844, 4, 12}, {848, 6, 12},
	{854, 4, 132}, {858, 3, 43}, {861, 4, 67}, {865, 6, 26},
	{871, 3, 43}, {874, 4, 67}, {878, 3, 98}, {881, 7, 88},
	{888, 4, 138}, {892, 7, 138}, {899, 7, 120}, {906, 11, 104},
	{917, 6, 47}, {923, 4, 44}, {927, 5, 44}, {932, 5, 44},
	{937, 5, 18}, {942, 5, 66}, {947, 3, 2}, {950, 4, 2},
	{954, 4, 2}, {958, 2, 41}, {960, 5, 10}, {965, 5, 67},
	{970, 8, 67}, {978, 3, 10}, {981, 5, 90}, {986, 4, 148},
	{990, 5, 148}, {995, 5, 117}, {1000, 4, 140}, {1004, 5, 140},
	{1009, 4, 131}, {1013, 3, 121}, {1016, 3, 1}, {1019, 4, 26},
	{1023, 4, 76}, {1027, 2, 45}, {1029, 5, 25}, {1034, 3, 30},
	{1037, 6, 30}, {1043, 4, 139}, {1047, 5, 106}, {1052, 3, 13},
	{1055, 4, 139}, {1059, 4, 46}, {1063, 7, 121}, {1070, 4, 18},
	{1074, 3, 139}, {1077, 5, 108}, {1082, 4, 58}, {1086, 3, 59},
	{1089, 7, 24}, {1096, 4, 26}, {1100, 4, 59}, {1104, 6, 29},
	{1110, 2, 43}, {1112, 4, 61}, {1116, 5, 85}, {1121, 5, 85},
	{1126, 4, 58}, {1130, 10, 130}, {1140, 3, 49}, {1143, 7, 49},
	{1150, 7, 94}, {1157, 3, 61}, {1160, 5, 49}, {1165, 5, 21},
	{1170, 3, 4}, {1173, 4, 116}, {1177, 4, 5}, {1181, 4, 122},
	{1185, 5, 70}, {1190, 6, 130}, {1196, 4, 78}, {1200, 2, 59},
	{1202, 5, 149}, {1207, 5, 149}, {1212, 3, 99}, {1215, 4, 99},
	{1219, 5, 85}, {1224, 3, 59}, {1227, 4, 95}, {1231, 5, 95},
	{1236, 4, 63}, {1240, 4, 23}, {1244, 5, 96}, {1249, 4, 96},
	{1253, 12, 19}, {1265, 5, 86}, {1270, 5, 26}, {1275, 6, 22},
	{1281, 4, 26}, {1285, 4, 26}, {1289, 4, 26}, {1293, 5, 20},
	{1298, 4, 20}, {1302, 4, 40}, {1306, 4, 13}, {1310, 5, 82},
}

const fenceTagBlob = "4thadaadbadocadsasciidocasmastroawkbashbatbatchbazelbicepbicepparambzlcc#c++caddycaddyfilecairo" +
	"capnpcapnprotocblcccfgcjsclcljcljsclojurecmakecmdcobcobolcompconfconsolecontainerfilecppcr" +
	"crystalcscsharpcsscsvctscucudacuecuhcxxddartdelphidhalldidiffdockerdockerfiledockerignoredos" +
	"dotenvearthfileearthlyeditorconfigedneexejselelispelixirelmemacs-lispenverberlerlangexexsf#f90" +
	"f95fennelfishfnlforthfortranfragfsfsharpfthfxgdgdscriptgeomgit-commitgit-configgitattributes" +
	"gitcommitgitconfiggitignoregleamglslgngnigogo.modgo.workgolanggomodgoworkgqlgradlegraphqlgroovyh" +
	"hahackhandlebarsharehaskellhaxehbshclheexhhihlslhpphshtmhtmlhttphurlhxhxmlinij2janetjava" +
	"java-propertiesjavascriptjinjajinja2jljqjsjsonjson5jsoncjsonljsonnetjsxjuliajustjustfilekdl" +
	"kotlinkshktktslatexleexlesslibsonnetliquidlispllllvmlualuaumakemakefilemarkdownmatlabmdmdx" +
	"mermaidmesonmjsmkmlmlxmmdmojomovemtsmustachemysqlnasmnclndjsonnginxnickelnimninjanixnjknu" +
	"nunjucksnushellobjcobjective-cobjectivecocamloctaveodinp6paspascalpatchpbtxtperlperl6phpphp-html" +
	"phtmlpip-requirementspklplpostgrespostgresqlpowershellprismaproprologpromqlpropertiesproto" +
	"protobufps1puppetpurescriptpurspwshpypy3pythonpython3rracketrakerakurbregorequirementsres" +
	"rescriptresirestrestructuredtextrktronrqrsrstrubyrustsassscalaschemescmscssshshellsolsolidity" +
	"sparqlsqlsqlitesssshssh_configsshconfigsshd_configstarlarksvsveltesvgsvhswiftsystemverilogtcl" +
	"terraformtextextprototfthrifttofutomltstsvtsxttlturtletwigtxtpbtyptypescripttypstvalavapivb" +
	"vb.netvbavbnetvbsverilogvertvhdvhdlvimvimscriptvisualbasicvuewasmwastwatwgslxmlyamlymlzigzsh"

var fenceTagTab = [325]detectIdx{
	{0, 3, 137}, {3, 3, 135}, {6, 3, 135}, {9, 4, 77},
	{13, 3, 135}, {16, 8, 77}, {24, 3, 45}, {27, 5, 69},
	{32, 3, 60}, {35, 4, 13}, {39, 3, 62}, {42, 5, 62},
	{47, 5, 108}, {52, 5, 123}, {57, 10, 123}, {67, 3, 108},
	{70, 1, 6}, {71, 2, 9}, {73, 3, 7}, {76, 5, 124},
	{81, 9, 124}, {90, 5, 144}, {95, 5, 129}, {100, 9, 129},
	{109, 3, 136}, {112, 2, 7}, {114, 3, 51}, {117, 3, 3},
	{120, 2, 64}, {122, 3, 39}, {125, 4, 39}, {129, 7, 39},
	{136, 5, 16}, {141, 3, 62}, {144, 3, 136}, {147, 5, 136},
	{152, 4, 85}, {156, 4, 51}, {160, 7, 13}, {167, 13, 14},
	{180, 3, 7}, {183, 2, 54}, {185, 7, 54}, {192, 2, 9},
	{194, 6, 9}, {200, 3, 25}, {203, 3, 116}, {206, 3, 4},
	{209, 2, 56}, {211, 4, 56}, {215, 3, 89}, {218, 3, 56},
	{221, 3, 7}, {224, 1, 52}, {225, 4, 31}, {229, 6, 98},
	{235, 5, 133}, {240, 2, 52}, {242, 4, 75}, {246, 6, 14},
	{252, 10, 14}, {262, 12, 112}, {274, 3, 62}, {277, 6, 13},
	{283, 9, 127}, {292, 7, 127}, {299, 12, 114}, {311, 3, 39},
	{314, 3, 34}, {317, 3, 73}, {320, 2, 64}, {322, 5, 64},
	{327, 6, 33}, {333, 3, 37}, {336, 10, 64}, {346, 3, 13},
	{349, 3, 72}, {352, 3, 35}, {355, 6, 35}, {361, 2, 33},
	{363, 3, 33}, {366, 2, 65}, {368, 3, 57}, {371, 3, 57},
	{374, 6, 141}, {380, 4, 102}, {384, 3, 141}, {387, 5, 137},
	{392, 7, 57}, {399, 4, 85}, {403, 2, 65}, {405, 6, 65},
	{411, 3, 137}, {414, 2, 87}, {416, 2, 84}, {418, 8, 84},
	{426, 4, 85}, {430, 10, 110}, {440, 10, 111}, {450, 13, 112},
	{463, 9, 110}, {472, 9, 111}, {481, 9, 112}, {490, 5, 80},
	{495, 4, 85}, {499, 2, 128}, {501, 3, 128}, {504, 2, 0},
	{506, 6, 109}, {512, 7, 109}, {519, 6, 0}, {525, 5, 109},
	{530, 6, 109}, {536, 3, 48}, {539, 6, 32}, {545, 7, 48},
	{552, 6, 32}, {558, 1, 6}, {559, 2, 143}, {561, 4, 146},
	{565, 10, 71}, {575, 4, 143}, {579, 7, 36}, {586, 4, 147},
	{590, 3, 71}, {593, 3, 49}, {596, 4, 34}, {600, 3, 146},
	{603, 4, 87}, {607, 3, 7}, {610, 2, 36}, {612, 3, 22},
	{615, 4, 22}, {619, 4, 117}, {623, 4, 118}, {627, 2, 147},
	{629, 4, 147}, {633, 3, 51}, {636, 2, 70}, {638, 5, 142},
	{643, 4, 8}, {647, 15, 104}, {662, 10, 3}, {672, 5, 70},
	{677, 6, 70}, {683, 2, 42}, {685, 2, 119}, {687, 2, 3},
	{689, 4, 19}, {693, 5, 105}, {698, 5, 19}, {703, 5, 19},
	{708, 7, 91}, {715, 3, 3}, {718, 5, 42}, {723, 4, 103},
	{727, 8, 103}, {735, 3, 92}, {738, 6, 28}, {744, 3, 13},
	{747, 2, 28}, {749, 3, 28}, {752, 5, 58}, {757, 4, 34},
	{761, 4, 107}, {765, 9, 91}, {774, 6, 74}, {780, 4, 64},
	{784, 2, 97}, {786, 4, 97}, {790, 3, 17}, {793, 4, 83},
	{797, 4, 15}, {801, 8, 15}, {809, 8, 27}, {817, 6, 100},
	{823, 2, 27}, {825, 3, 27}, {828, 7, 79}, {835, 5, 125},
	{840, 3, 3}, {843, 2, 15}, {845, 2, 38}, {847, 3, 100},
	{850, 3, 79}, {853, 4, 82}, {857, 4, 145}, {861, 3, 4},
	{864, 8, 71}, {872, 5, 18}, {877, 4, 45}, {881, 3, 134},
	{884, 6, 19}, {890, 5, 68}, {895, 6, 134}, {901, 3, 53},
	{904, 5, 126}, {909, 3, 50}, {912, 3, 70}, {915, 2, 93},
	{917, 8, 70}, {925, 7, 93}, {932, 4, 55}, {936, 11, 55},
	{947, 10, 55}, {957, 5, 38}, {962, 6, 100}, {968, 4, 81},
	{972, 2, 67}, {974, 3, 98}, {977, 6, 98}, {983, 5, 75},
	{988, 5, 130}, {993, 4, 43}, {997, 5, 67}, {1002, 3, 11},
	{1005, 8, 12}, {1013, 5, 12}, {1018, 16, 115}, {1034, 3, 132},
	{1037, 2, 43}, {1039, 8, 18}, {1047, 10, 18}, {1057, 10, 44},
	{1067, 6, 88}, {1073, 3, 138}, {1076, 6, 138}, {1082, 6, 120},
	{1088, 10, 104}, {1098, 5, 47}, {1103, 8, 47}, {1111, 3, 44},
	{1114, 6, 101}, {1120, 10, 66}, {1130, 4, 66}, {1134, 4, 44},
	{1138, 2, 2}, {1140, 3, 2}, {1143, 6, 2}, {1149, 7, 2},
	{1156, 1, 41}, {1157, 6, 140}, {1163, 4, 10}, {1167, 4, 67},
	{1171, 2, 10}, {1173, 4, 90}, {1177, 12, 115}, {1189, 3, 148},
	{1192, 8, 148}, {1200, 4, 148}, {1204, 4, 117}, {1208, 16, 76},
	{1224, 3, 140}, {1227, 3, 131}, {1230, 2, 121}, {1232, 2, 1},
	{1234, 3, 76}, {1237, 4, 10}, {1241, 4, 1}, {1245, 4, 25},
	{1249, 5, 30}, {1254, 6, 139}, {1260, 3, 139}, {1263, 4, 106},
	{1267, 2, 13}, {1269, 5, 13}, {1274, 3, 46}, {1277, 8, 46},
	{1285, 6, 121}, {1291, 3, 18}, {1294, 6, 18}, {1300, 2, 139},
	{1302, 3, 113}, {1305, 10, 113}, {1315, 9, 113}, {1324, 11, 113},
	{1335, 8, 108}, {1343, 2, 59}, {1345, 6, 24}, {1351, 3, 26},
	{1354, 3, 59}, {1357, 5, 29}, {1362, 13, 59}, {1375, 3, 61},
	{1378, 9, 49}, {1387, 3, 58}, {1390, 9, 130}, {1399, 2, 49},
	{1401, 6, 94}, {1407, 4, 49}, {1411, 4, 21}, {1415, 2, 4},
	{1417, 3, 116}, {1420, 3, 5}, {1423, 3, 122}, {1426, 6, 122},
	{1432, 4, 70}, {1436, 5, 130}, {1441, 3, 78}, {1444, 10, 4},
	{1454, 5, 78}, {1459, 4, 149}, {1463, 4, 149}, {1467, 2, 99},
	{1469, 6, 99}, {1475, 3, 99}, {1478, 5, 99}, {1483, 3, 99},
	{1486, 7, 59}, {1493, 4, 85}, {1497, 3, 95}, {1500, 4, 95},
	{1504, 3, 63}, {1507, 9, 63}, {1516, 11, 99}, {1527, 3, 23},
	{1530, 4, 96}, {1534, 4, 96}, {1538, 3, 96}, {1541, 4, 86},
	{1545, 3, 26}, {1548, 4, 20}, {1552, 3, 20}, {1555, 3, 40},
	{1558, 3, 13},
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
