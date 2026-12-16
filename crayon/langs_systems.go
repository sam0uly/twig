package crayon

var goLang = &Language{
	name:     "go",
	extFiles: ".go",
	words: "break case chan const continue default defer else fallthrough for func go goto if " +
		"import interface map package range return select struct switch type var|any bool " +
		"byte comparable complex64 complex128 error float32 float64 int int8 int16 int32 " +
		"int64 rune string uint uint8 uint16 uint32 uint64 uintptr|nil iota|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet1,
	fastScan: fsCode,
	literals: litGo | litPrintf,
	flags:    lfHints | lfNumSuffix,
}

var rustLang = &Language{
	name:     "rust",
	extFiles: ".rs",
	words: "as async await break const continue crate dyn else enum extern fn for if impl in " +
		"let loop match mod move mut pub ref return self static struct super trait type " +
		"unsafe use where while|bool char f32 f64 i8 i16 i32 i64 i128 isize str u8 u16 u32 " +
		"u64 u128 usize String Vec Option Result Box Self|None Some Ok Err|true false",
	lineCmt:  cmtSlash,
	docCmt:   docRust,
	block:    blkC,
	strRule:  strSet2,
	fastScan: fsCode,
	rawMask:  1 << rawRust,
	literals: litChar | litRust | litBraceFmt,
	flags:    lfDocBlock | lfHints | lfNest | lfNumSuffix,
}

var cLang = &Language{
	name:     "c",
	extFiles: ".c .h",
	words: "auto break case const continue default do else enum extern for goto if inline " +
		"register restrict return sizeof static struct switch typedef union volatile while " +
		"_Atomic _Thread_local thread_local _Alignas _Alignof _BitInt _Decimal32 _Decimal64 " +
		"_Decimal128 _Decimal64x _Decimal128x _Float16 _Float32 _Float32x _Float64 _Float64x " +
		"_Float128 _Float128x _Generic _Noreturn _Static_assert typeof typeof_unqual " +
		"__typeof __typeof__ __attribute__ defined|char double float int long short signed " +
		"unsigned void size_t ssize_t bool wchar_t wint_t wctrans_t wctype_t mbstate_t " +
		"char8_t char16_t char32_t time_t clock_t fpos_t div_t ldiv_t lldiv_t imaxdiv_t " +
		"max_align_t jmp_buf sig_atomic_t va_list FILE fenv_t fexcept_t complex imaginary " +
		"atomic_bool atomic_char atomic_schar atomic_uchar atomic_short atomic_ushort " +
		"atomic_int atomic_uint atomic_long atomic_ulong atomic_llong atomic_ullong " +
		"atomic_flag thrd_t thrd_start_t mtx_t cnd_t tss_t tss_dtor_t once_flag int8_t " +
		"int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t ptrdiff_t|NULL|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet3,
	fastScan: fsCode,
	literals: litPrintf,
	flags:    lfDocBlock | lfHints | lfPreproc | lfNumSuffix,
}

var cppLang = &Language{
	name:     "cpp",
	extFiles: ".cc .cpp .cxx .hpp .hh .hxx .ino .cppm .ixx .inl",
	words: "alignas alignof auto break case catch class co_await co_return co_yield concept " +
		"const constexpr consteval constinit continue decltype default delete do " +
		"dynamic_cast else enum explicit export extern final for friend goto if import " +
		"inline module mutable namespace new noexcept operator override private protected " +
		"public register reinterpret_cast requires return sizeof static static_assert " +
		"static_cast struct switch template this throw try typedef typeid typename union " +
		"using virtual volatile while _Atomic _Thread_local thread_local _Alignas _Alignof " +
		"_BitInt _Decimal32 _Decimal64 _Decimal128 _Decimal64x _Decimal128x _Float16 " +
		"_Float32 _Float32x _Float64 _Float64x _Float128 _Float128x _Generic _Noreturn " +
		"_Static_assert typeof typeof_unqual __typeof __typeof__ __attribute__ defined|bool " +
		"char char8_t wchar_t double float int long short signed unsigned void size_t int8_t " +
		"int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t string string_view " +
		"vector map set unordered_map unique_ptr shared_ptr optional span array tuple pair " +
		"wint_t wctrans_t wctype_t mbstate_t char16_t char32_t time_t clock_t fpos_t div_t " +
		"ldiv_t lldiv_t imaxdiv_t max_align_t jmp_buf sig_atomic_t va_list FILE fenv_t " +
		"fexcept_t complex imaginary atomic_bool atomic_char atomic_schar atomic_uchar " +
		"atomic_short atomic_ushort atomic_int atomic_uint atomic_long atomic_ulong " +
		"atomic_llong atomic_ullong atomic_flag thrd_t thrd_start_t mtx_t cnd_t tss_t " +
		"tss_dtor_t once_flag|nullptr NULL|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet3,
	fastScan: fsCode,
	rawMask:  1 << rawCpp,
	literals: litDigitQuote | litPrintf,
	flags:    lfDocBlock | lfHints | lfPreproc | lfNumSuffix,
}

var zigLang = &Language{
	name:     "zig",
	extFiles: ".zig",
	words: "align allowzero and anyframe anytype asm async await break callconv catch comptime " +
		"const continue defer else enum errdefer error export extern fn for if inline " +
		"noalias noinline nosuspend opaque or orelse packed pub resume return linksection " +
		"struct suspend switch test threadlocal try union unreachable usingnamespace var " +
		"volatile while|anyerror bool comptime_float comptime_int f16 f32 f64 f80 f128 i8 " +
		"i16 i32 i64 i128 isize u8 u16 u32 u64 u128 usize void noreturn type anyopaque|null " +
		"undefined|true false",
	lineCmt: cmtSlash,
	docCmt:  docRust,
	strRule: strSet3,
	flags:   lfHints | lfLineStrBackslash,
}

var asmLang = &Language{
	name:     "asm",
	extFiles: ".s .asm .nasm",
	words: "add and call cmp dec div idiv imul inc int jmp je jne jg jge jl jle jnz jz lea mov " +
		"mul neg nop or pop push ret sar sbb shl shr sub syscall test xor|al ah ax eax rax " +
		"bl bh bx ebx rbx cl ch cx ecx rcx dl dh dx edx rdx rsi rdi rbp rsp r8 r9 r10 r11 " +
		"r12 r13 r14 r15 byte dword qword word ptr",
	lineCmt: cmtSemiHash,
	strRule: strSet3,
	flags:   lfNoCase,
}

var solidityLang = &Language{
	name:     "solidity",
	extFiles: ".sol",
	words: "abstract break calldata catch constant constructor continue contract delete do else " +
		"emit enum error event external fallback for function if immutable import indexed " +
		"interface internal is library mapping memory modifier new override payable pragma " +
		"private public pure receive return returns storage struct throw try unchecked using " +
		"view virtual while|address bool bytes bytes1 bytes32 int int8 int32 int64 int128 " +
		"int256 string uint uint8 uint32 uint64 uint128 uint256||true false",
	lineCmt: cmtSlash,
	docCmt:  docTripleSlash,
	block:   blkC,
	strRule: strSet3,
	flags:   lfDocBlock | lfHints,
}

// dLang is D. /* */ block comments do not nest, while /+ +/ comments nest
// via the alternate-block rule.
var dLang = &Language{
	name:     "d",
	extFiles: ".d .di",
	words: "abstract alias asm assert auto body break case cast catch class const continue " +
		"debug default delegate delete do else enum export extern final finally for foreach " +
		"function goto if immutable import in inout interface invariant is lazy macro mixin " +
		"module new nothrow out override package pragma private protected public pure ref " +
		"return scope shared static struct super switch synchronized template this throw try " +
		"typeid typeof union unittest version volatile while with|bool byte ubyte short " +
		"ushort int uint long ulong cent ucent char wchar dchar float double real ifloat " +
		"idouble ireal cfloat cdouble creal void string wstring dstring|null|true false",
	lineCmt:  cmtSlash,
	docCmt:   docTripleSlash,
	block:    blkC,
	blockAlt: blkD,
	strRule:  strSet1,
	rawMask:  1 << rawRust,
	flags:    lfDocBlock | lfHints | lfNumSuffix,
}

// nimLang is Nim. # ends a line and #[ ]# are its block comments, which nest;
// one block pair per table, so they are the block. The block check runs before
// the line comment check, so "#[" opens the block rather than the comment.
var nimLang = &Language{
	name:     "nim",
	extFiles: ".nim .nims .nimble",
	words: "addr and as asm bind block break case cast concept const continue converter defer " +
		"discard distinct div do elif else end enum except export finally for from func if " +
		"import in include interface is isnot iterator let macro method mixin mod not notin " +
		"of or out proc ptr raise return shl shr static template try type using var when " +
		"while xor yield|int int8 int16 int32 int64 uint uint8 uint16 uint32 uint64 float " +
		"float32 float64 bool char string cstring range seq array set tuple object ref|nil|" +
		"true false",
	lineCmt:  cmtHash,
	block:    blkNim,
	strRule:  strSet4,
	rawMask:  1 << rawNim,
	literals: litRawTriple,
	flags:    lfHints | lfNest,
}

// crystalLang is Crystal. A %w(...) word list is not expressed: it scans as a
// modulo operator and parens.
var crystalLang = &Language{
	name:     "crystal",
	extFiles: ".cr",
	words: "abstract alias annotation as as? asm begin break case class def do else elsif end " +
		"ensure enum extend for fun if in include lib macro module next of out pointerof " +
		"private protected require rescue return select self sizeof struct super then type " +
		"typeof union unless until when while with yield|Bool Char Float32 Float64 Int8 " +
		"Int16 Int32 Int64 UInt8 UInt16 UInt32 UInt64 String Symbol Array Hash Tuple Set " +
		"Range Nil|nil|true false",
	lineCmt:  cmtHash,
	strRule:  strSet5,
	literals: litWordSuffix | litRuby,
	heredoc:  hdRuby,
	flags:    lfAtoms | lfHints | lfNumSuffix,
}

// Objective-C adds @-directives and @"..." NSString literals to C. The .m
// extension is assigned to Objective-C rather than MATLAB.
// @-directives (@interface, @end, @property, etc.) are matched via atObjC
// rather than bare keywords that would collide with C variable names.
var objcLang = &Language{
	name:     "objc",
	extFiles: ".m .mm",
	words: "auto break case const continue default do else enum extern for goto if inline " +
		"register restrict return sizeof static struct switch typedef union volatile while " +
		"_Atomic _Thread_local thread_local _Alignas _Alignof _BitInt _Decimal32 _Decimal64 " +
		"_Decimal128 _Decimal64x _Decimal128x _Float16 _Float32 _Float32x _Float64 _Float64x " +
		"_Float128 _Float128x _Generic _Noreturn _Static_assert typeof typeof_unqual " +
		"__typeof __typeof__ __attribute__ defined|char double float int long short signed " +
		"unsigned void size_t ssize_t bool wchar_t wint_t wctrans_t wctype_t mbstate_t " +
		"char8_t char16_t char32_t time_t clock_t fpos_t div_t ldiv_t lldiv_t imaxdiv_t " +
		"max_align_t jmp_buf sig_atomic_t va_list FILE fenv_t fexcept_t complex imaginary " +
		"atomic_bool atomic_char atomic_schar atomic_uchar atomic_short atomic_ushort " +
		"atomic_int atomic_uint atomic_long atomic_ulong atomic_llong atomic_ullong " +
		"atomic_flag thrd_t thrd_start_t mtx_t cnd_t tss_t tss_dtor_t once_flag int8_t " +
		"int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t ptrdiff_t BOOL id SEL " +
		"Class instancetype|NULL nil Nil|YES NO true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet3,
	fastScan: fsCode,
	literals: litPrintf,
	atPrefix: atObjC,
	flags:    lfDocBlock | lfHints | lfPreproc | lfNumSuffix,
}

// cudaLang extends C++ keywords and types with execution-space qualifiers
// and built-in launch variables.
var cudaLang = &Language{
	name:     "cuda",
	extFiles: ".cu .cuh",
	words: "alignas alignof auto break case catch class co_await co_return co_yield concept " +
		"const constexpr consteval constinit continue decltype default delete do " +
		"dynamic_cast else enum explicit export extern final for friend goto if import " +
		"inline module mutable namespace new noexcept operator override private protected " +
		"public register reinterpret_cast requires return sizeof static static_assert " +
		"static_cast struct switch template this throw try typedef typeid typename union " +
		"using virtual volatile while _Atomic _Thread_local thread_local _Alignas _Alignof " +
		"_BitInt _Decimal32 _Decimal64 _Decimal128 _Decimal64x _Decimal128x _Float16 " +
		"_Float32 _Float32x _Float64 _Float64x _Float128 _Float128x _Generic _Noreturn " +
		"_Static_assert typeof typeof_unqual __typeof __typeof__ __attribute__ defined " +
		"__global__ __device__ __host__ __shared__ __constant__ __launch_bounds__ " +
		"__grid_constant__ __managed__ __restrict__ gridDim blockDim blockIdx threadIdx " +
		"warpSize|bool char char8_t wchar_t double float int long short signed unsigned void " +
		"size_t int8_t int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t string " +
		"string_view vector map set unordered_map unique_ptr shared_ptr optional span array " +
		"tuple pair wint_t wctrans_t wctype_t mbstate_t char16_t char32_t time_t clock_t " +
		"fpos_t div_t ldiv_t lldiv_t imaxdiv_t max_align_t jmp_buf sig_atomic_t va_list FILE " +
		"fenv_t fexcept_t complex imaginary atomic_bool atomic_char atomic_schar " +
		"atomic_uchar atomic_short atomic_ushort atomic_int atomic_uint atomic_long " +
		"atomic_ulong atomic_llong atomic_ullong atomic_flag thrd_t thrd_start_t mtx_t cnd_t " +
		"tss_t tss_dtor_t once_flag dim3 float2 float3 float4 double2 int2 int3 int4 uint2 " +
		"uint3 uint4 cudaStream_t cudaEvent_t cudaError_t|nullptr NULL|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet3,
	fastScan: fsCode,
	rawMask:  1 << rawCpp,
	literals: litDigitQuote | litPrintf,
	flags:    lfDocBlock | lfHints | lfPreproc | lfNumSuffix,
}

// fortranLang uses case-insensitive keywords (noCase), dot-less boolean words
// so dots stay punctuation around .true./.false., and doubled-quote escapes
// (” and "").
var fortranLang = &Language{
	name:     "fortran",
	extFiles: ".f .f90 .f95 .f03 .f08 .for",
	words: "allocate allocatable assign block call case class close common contains continue " +
		"cycle data deallocate dimension do else elseif end enddo endif entry equivalence " +
		"exit external forall format function go if implicit import include inquire intent " +
		"interface intrinsic kind module namelist nullify open optional parameter pause " +
		"pointer precision print private procedure program protected public pure read " +
		"recursive result return rewind save select sequence stop subroutine target then to " +
		"type use where while write|character complex double integer logical real||true false",
	lineCmt: cmtBang,
	strRule: strSet6,
	flags:   lfNoCase,
}

// verilogLang is Verilog and SystemVerilog together: one keyword list, since
// SystemVerilog only adds to Verilog's.
var verilogLang = &Language{
	name:     "verilog",
	extFiles: ".v .sv .svh .vh",
	words: "always always_comb always_ff always_latch and assign automatic begin buf case casex " +
		"casez cmos config const deassign default defparam disable else end endcase " +
		"endfunction endgenerate endmodule endprimitive endspecify endtable endtask event " +
		"for force forever fork function generate genvar if ifnone include initial inout " +
		"input instance join localparam module nand negedge nmos nor not notif0 notif1 or " +
		"output parameter pmos posedge primitive pull0 pull1 pulldown pullup rcmos realtime " +
		"reg release repeat rnmos rpmos rtran rtranif0 rtranif1 scalared signed small " +
		"specify specparam strong0 strong1 supply0 supply1 table task tran tranif0 tranif1 " +
		"tri tri0 tri1 triand trior trireg unsigned use vectored wait wand weak0 weak1 while " +
		"wire wor xnor xor|bit byte chandle int integer logic longint real shortint " +
		"shortreal string struct time union void",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet7,
	literals: litSized,
	flags:    lfHints,
}

var gleamLang = &Language{
	name:     "gleam",
	extFiles: ".gleam",
	words: "as assert auto case const delegate derive echo else fn if implement import let " +
		"macro opaque panic pub test todo type use|BitArray Bool Dynamic Float Int List Nil " +
		"Option Result String UtfCodepoint|Error None Ok Some|True False",
	lineCmt:  cmtSlash,
	docCmt:   docQuadSlash,
	strRule:  strSet2,
	atPrefix: atDecorator,
	flags:    lfHints,
}

var odinLang = &Language{
	name:     "odin",
	extFiles: ".odin",
	words: "asm auto_cast bit_field bit_set break case cast context continue defer distinct do " +
		"dynamic else enum fallthrough for foreign if import in map matrix not_in or_break " +
		"or_continue or_else or_return package proc return struct switch transmute typeid " +
		"union using when where|any b8 b16 b32 b64 bool byte complex32 complex64 complex128 " +
		"cstring f16 f32 f64 i8 i16 i32 i64 i128 int quaternion64 quaternion128 " +
		"quaternion256 rawptr rune string u8 u16 u32 u64 u128 uint uintptr|nil|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet1,
	atPrefix: atDecorator,
	flags:    lfHints | lfNest | lfNumSuffix,
}

var mojoLang = &Language{
	name:     "mojo",
	extFiles: ".mojo .🔥",
	words: "alias and as assert async await borrowed break case class continue def del elif " +
		"else except finally fn for from global if import in inout is lambda match mut " +
		"nonlocal not or out owned pass raise raises read ref return struct trait try var " +
		"while with yield|AnyType BFloat16 Bool Copyable DType Dict Float16 Float32 Float64 " +
		"Int Int8 Int16 Int32 Int64 List Movable Object Optional Pointer SIMD Set String " +
		"StringLiteral Tuple UInt8 UInt16 UInt32 UInt64 UnsafePointer Variant bool bytes cls " +
		"float int self str|Ellipsis None NotImplemented|False True",
	lineCmt:  cmtHash,
	strRule:  strSet8,
	rawMask:  1 << rawPython,
	literals: litPrintf,
	atPrefix: atDecorator,
	flags:    lfHints | lfNumSuffix,
}

var glslLang = &Language{
	name:     "glsl",
	extFiles: ".glsl .vert .frag .geom .tesc .tese .comp",
	words: "attribute break buffer case centroid coherent const continue default discard do " +
		"else flat for highp if in inout invariant layout lowp mediump noperspective out " +
		"patch precise readonly restrict return sample shared smooth struct subroutine " +
		"switch uniform varying volatile while writeonly|atomic_uint bool bvec2 bvec3 bvec4 " +
		"dmat2 dmat3 dmat4 double dvec2 dvec3 dvec4 float iimage2D image2D int isampler2D " +
		"ivec2 ivec3 ivec4 mat2 mat2x2 mat2x3 mat2x4 mat3 mat3x2 mat3x3 mat3x4 mat4 mat4x2 " +
		"mat4x3 mat4x4 sampler1D sampler2D sampler2DArray sampler2DShadow sampler3D " +
		"samplerBuffer samplerCube samplerCubeShadow uimage2D uint usampler2D uvec2 uvec3 " +
		"uvec4 vec2 vec3 vec4 void|gl_FragColor gl_FragCoord gl_GlobalInvocationID " +
		"gl_InstanceID gl_LocalInvocationID gl_Position gl_VertexID gl_WorkGroupID " +
		"gl_WorkGroupSize|true false",
	lineCmt: cmtSlash,
	block:   blkC,
	strRule: strSet7,
	flags:   lfHints | lfPreproc | lfNumSuffix,
}

var wgslLang = &Language{
	name:     "wgsl",
	extFiles: ".wgsl",
	words: "alias break case const const_assert continue continuing default diagnostic discard " +
		"else enable fallthrough fn for if let loop override requires return struct switch " +
		"var while|array atomic bool f16 f32 function i32 mat2x2 mat2x2f mat2x3 mat2x4 " +
		"mat3x2 mat3x3 mat3x3f mat3x4 mat4x2 mat4x3 mat4x4 mat4x4f private ptr sampler " +
		"sampler_comparison storage texture_1d texture_2d texture_2d_array texture_3d " +
		"texture_cube texture_depth_2d texture_storage_2d u32 uniform vec2 vec2f vec2i vec2u " +
		"vec3 vec3f vec3i vec3u vec4 vec4f vec4i vec4u workgroup||true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	atPrefix: atDecorator,
	flags:    lfHints | lfNest | lfNumSuffix,
}

var hlslLang = &Language{
	name:     "hlsl",
	extFiles: ".hlsl .hlsli .fx .fxh",
	words: "break case cbuffer centroid class column_major compile const continue default " +
		"discard do else export extern for groupshared if in inline inout interface line " +
		"lineadj linear namespace nointerpolation noperspective out packoffset pass point " +
		"precise register return row_major sample shared snorm stateblock static struct " +
		"switch tbuffer technique technique10 technique11 triangle triangleadj typedef " +
		"uniform unorm unsigned volatile while|AppendStructuredBuffer BlendState Buffer " +
		"ByteAddressBuffer ConsumeStructuredBuffer DepthStencilState RasterizerState " +
		"RWBuffer RWByteAddressBuffer RWStructuredBuffer RWTexture1D RWTexture2D RWTexture3D " +
		"SamplerComparisonState SamplerState StructuredBuffer Texture1D Texture1DArray " +
		"Texture2D Texture2DArray Texture2DMS Texture3D TextureCube TextureCubeArray bool " +
		"bool2 bool3 bool4 double double2 double3 double4 dword float float2 float2x2 float3 " +
		"float3x3 float4 float4x4 half half2 half3 half4 int int2 int3 int4 matrix " +
		"min16float sampler string uint uint2 uint3 uint4 vector void||true false",
	lineCmt: cmtSlash,
	block:   blkC,
	strRule: strSet7,
	flags:   lfHints | lfPreproc | lfNumSuffix,
}

var vhdlLang = &Language{
	name:     "vhdl",
	extFiles: ".vhd .vhdl",
	words: "abs access after alias all and architecture array assert attribute begin block body " +
		"buffer bus case component configuration constant disconnect downto else elsif end " +
		"entity exit file for function generate generic group guarded if impure in inertial " +
		"inout is label library linkage literal loop map mod nand new next nor not of on " +
		"open or others out package port postponed procedure process pure range record " +
		"register reject rem report return rol ror select severity shared signal sla sll sra " +
		"srl subtype then to transport type unaffected units until use variable wait when " +
		"while with xnor xor|bit bit_vector boolean character integer natural positive real " +
		"signed std_logic std_logic_vector std_ulogic string time unsigned|null|true false",
	lineCmt:  cmtDash,
	block:    blkC,
	strRule:  strSet9,
	literals: litChar,
	flags:    lfNoCase,
}

var watLang = &Language{
	name:     "wat",
	extFiles: ".wat .wast",
	words: "align block br br_if br_table call call_indirect const data drop elem else end " +
		"export func get global if import local loop memory module mut nop offset param ref " +
		"result return select set start table tee then type unreachable|anyref externref f32 " +
		"f64 funcref i32 i64 v128",
	lineCmt: cmtDblSemi,
	block:   blkWat,
	strRule: strSet7,
	flags:   lfVars | lfHyphen | lfNest,
}

var llvmLang = &Language{
	name:     "llvm",
	extFiles: ".ll",
	words: "add addrspace addrspacecast align alloca alwaysinline and argmemonly ashr asm " +
		"atomicrmw attributes available_externally bitcast br byval call callbr catchpad " +
		"catchret catchswitch cleanuppad cleanupret cmpxchg comdat common constant " +
		"datalayout declare define dllexport dllimport dso_local dso_preemptable eq exact " +
		"external extern_weak extractelement extractvalue fadd fast fcmp fdiv fence fmul " +
		"fpext fptosi fptoui fptrunc freeze frem fsub getelementptr global icmp inbounds " +
		"indirectbr inreg insertelement insertvalue internal inttoptr invoke label " +
		"landingpad linkonce linkonce_odr load local_unnamed_addr lshr metadata module mul " +
		"musttail ne noalias nocapture noinline nonnull noreturn nosync notail noundef " +
		"nounwind nsw nuw oeq oge ogt ole olt one optnone or ord phi private ptrtoint " +
		"readonly readnone resume ret returned sdiv section select sext sge sgt shl " +
		"shufflevector signext sitofp sle slt source_filename srem sret store sub switch " +
		"tail target thread_local to triple trunc type udiv uge ugt uitofp ule ult " +
		"unnamed_addr unreachable urem uwtable va_arg volatile weak weak_odr willreturn " +
		"writeonly xor zeroext zext|bfloat double float fp128 half i1 i8 i16 i32 i64 i128 " +
		"opaque ptr token void x86_fp80|none null poison undef zeroinitializer|true false",
	lineCmt:  cmtSemi,
	strRule:  strSet7,
	atPrefix: atDecorator,
}

var pascalLang = &Language{
	name:     "pascal",
	extFiles: ".pas .pp .dpr .lpr",
	words: "abstract and array as asm begin case class const constructor destructor " +
		"dispinterface div do downto else end except exports file finalization finally for " +
		"function goto if implementation in inherited initialization inline interface is " +
		"label library mod not object of on operator or out overload override packed private " +
		"procedure program property protected public published raise record repeat " +
		"resourcestring sealed set shl shr static strict then threadvar to try type unit " +
		"until uses var virtual while with xor|ansistring boolean byte cardinal char comp " +
		"currency double extended int64 integer longint longword pchar pointer real shortint " +
		"single smallint string uint64 variant widechar widestring word|nil|true false",
	lineCmt:  cmtSlash,
	block:    blkPascal,
	blockAlt: blkML,
	strRule:  strSet10,
	flags:    lfHints | lfNoCase,
}
