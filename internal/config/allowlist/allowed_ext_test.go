// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package allowedext

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestIsAllowedExt(t *testing.T) {
	tests := []struct {
		ext  string
		want bool
	}{
		{".go", true},
		{".GO", true},
		{".java", true},
		{".ts", true},
		{".tsx", true},
		{".astro", true},
		{".ASTRO", true},
		{".py", true},
		{".php", true},
		{".PHP", true},
		{".phtml", true},
		{".PHTML", true},
		{".rs", true},
		{".R", true},
		{".r", true},
		{".ets", true},
		{".ETS", true},
		{".json5", true},
		{".JSON5", true},
		{".jsonc", true},
		{".JSONC", true},
		{".kt", true},
		{".KT", true},
		{".kts", true},
		{".KTS", true},
		{".fs", true},
		{".FS", true},
		{".fsi", true},
		{".FSI", true},
		{".fsx", true},
		{".FSX", true},
		{".ftl", true},
		{".FTL", true},
		{".ftlh", true},
		{".FTLH", true},
		{".ftlx", true},
		{".FTLX", true},
		{".hbs", true},
		{".HBS", true},
		{".mustache", true},
		{".MUSTACHE", true},
		{".jinja2", true},
		{".JINJA2", true},
		{".j2", true},
		{".J2", true},
		{".pug", true},
		{".PUG", true},
		{".ejs", true},
		{".EJS", true},
		{".liquid", true},
		{".LIQUID", true},
		{".njk", true},
		{".NJK", true},
		{".haml", true},
		{".HAML", true},
		{".slim", true},
		{".SLIM", true},
		{".erb", true},
		{".ERB", true},
		{".graphql", true},
		{".GRAPHQL", true},
		{".gql", true},
		{".GQL", true},
		{".prisma", true},
		{".PRISMA", true},
		{".jl", true},
		{".JL", true},
		{".hcl", true},
		{".HCL", true},
		{".m", true},
		{".tfvars", true},
		{".TFVARS", true},
		{".bicep", true},
		{".BICEP", true},
		{".proto", true},
		{".PROTO", true},
		{".nix", true},
		{".NIX", true},
		{".hs", true},
		{".HS", true},
		{".lhs", true},
		{".LHS", true},
		{".nim", true},
		{".NIM", true},
		{".nims", true},
		{".NIMS", true},
		{".nimble", true},
		{".NIMBLE", true},
		{".nu", true},
		{".NU", true},
		{".ipynb", true},
		{".IPYNB", true},
		{".elm", true},
		{".ELM", true},
		{".properties", true},
		{".PROPERTIES", true},
		{".po", true},
		{".PO", true},
		{".pot", true},
		{".POT", true},
		{".jsonnet", true},
		{".JSONNET", true},
		{".libsonnet", true},
		{".LIBSONNET", true},
		{".zig", true},
		{".ZIG", true},
		{".thrift", true},
		{".THRIFT", true},
		{".bzl", true},
		{".BZL", true},
		{".bazel", true},
		{".BAZEL", true},
		{".star", true},
		{".STAR", true},
		{".capnp", true},
		{".CAPNP", true},
		{".ml", true},
		{".ML", true},
		{".mli", true},
		{".MLI", true},
		{".re", true},
		{".RE", true},
		{".rei", true},
		{".REI", true},
		{".v", true},
		{".V", true},
		{".sv", true},
		{".SV", true},
		{".vh", true},
		{".VH", true},
		{".vhd", true},
		{".VHD", true},
		{".vhdl", true},
		{".VHDL", true},
		{".sol", true},
		{".SOL", true},
		{".vy", true},
		{".VY", true},
		{".rego", true},
		{".REGO", true},
		{".cu", true},
		{".CU", true},
		{".cuh", true},
		{".CUH", true},
		{".hip", true},
		{".HIP", true},
		{".glsl", true},
		{".GLSL", true},
		{".hlsl", true},
		{".HLSL", true},
		{".wgsl", true},
		{".WGSL", true},
		{".metal", true},
		{".METAL", true},
		{".ps1", true},
		{".PS1", true},
		{".psm1", true},
		{".PSM1", true},
		{".psd1", true},
		{".PSD1", true},
		{".clj", true},
		{".CLJ", true},
		{".cljs", true},
		{".CLJS", true},
		{".cljc", true},
		{".CLJC", true},
		{".edn", true},
		{".EDN", true},
		{".move", true},
		{".MOVE", true},
		{".dhall", true},
		{".DHALL", true},
		{".txt", false},
		{".md", false},
		{".png", false},
		{".lock", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.ext, func(t *testing.T) {
			if got := IsAllowedExt(tt.ext); got != tt.want {
				t.Errorf("IsAllowedExt(%q) = %v, want %v", tt.ext, got, tt.want)
			}
		})
	}
}

// TestAllowlistKeepsEveryTestedExtension ties the explicit table in
// TestIsAllowedExt to supported_file_types.json. The table above can only test
// what it lists, so on its own it keeps passing when an entry disappears from the
// file: the case simply stops being exercised, and the suite gets greener while
// the allowlist gets smaller. Dropping a listed extension from the file is the
// shape an accidental deletion takes, so that direction is asserted here.
//
// The reverse direction, an allowlisted extension with no case in the table, is
// deliberately not a failure: the table is far smaller than the allowlist, and
// requiring a case for every entry would mean touching this test for every
// language PR. What is guaranteed here is that nothing the table covers can be
// removed unnoticed.
func TestAllowlistKeepsEveryTestedExtension(t *testing.T) {
	raw, err := os.ReadFile("supported_file_types.json")
	if err != nil {
		t.Fatalf("read supported_file_types.json: %v", err)
	}
	var exts []string
	if err := json.Unmarshal(raw, &exts); err != nil {
		t.Fatalf("parse supported_file_types.json: %v", err)
	}
	if len(exts) == 0 {
		t.Fatal("supported_file_types.json has no extensions")
	}

	allowed := make(map[string]bool, len(exts))
	for _, ext := range exts {
		if ext != strings.ToLower(ext) {
			t.Errorf("allowlist entry %q is not lower case; matching lowercases the input, so a mixed-case entry can never be hit", ext)
		}
		if !strings.HasPrefix(ext, ".") {
			t.Errorf("allowlist entry %q does not start with a dot", ext)
		}
		if allowed[ext] {
			t.Errorf("allowlist entry %q is listed more than once", ext)
		}
		allowed[ext] = true
	}

	tested := []string{
		".go", ".java", ".ts", ".tsx", ".astro", ".py", ".pyi", ".php", ".phtml",
		".rs", ".r", ".ets", ".json5", ".jsonc", ".kt", ".kts", ".fs", ".fsi", ".fsx",
		".ftl", ".ftlh", ".ftlx", ".hbs", ".mustache", ".jinja2", ".j2", ".pug", ".graphql",
		".ejs", ".liquid", ".njk",
		".haml", ".slim", ".erb",
		".js", ".jsx", ".c", ".h", ".cpp", ".cc", ".cxx", ".hpp", ".hxx", ".cs",
		".rb", ".sh", ".bash", ".zsh", ".sql", ".css", ".scss", ".html", ".xml", ".yaml",
		".yml", ".json", ".toml", ".lua", ".swift", ".cu", ".cuh", ".hip",
	}
	for _, ext := range tested {
		if !allowed[ext] {
			t.Errorf("supported_file_types.json no longer lists %q, but TestIsAllowedExt expects it to be allowed", ext)
			continue
		}
		if !IsAllowedExt(ext) {
			t.Errorf("IsAllowedExt(%q) = false for an extension listed in supported_file_types.json", ext)
		}
		if upper := strings.ToUpper(ext); !IsAllowedExt(upper) {
			t.Errorf("IsAllowedExt(%q) = false: matching must be case-insensitive", upper)
		}
	}
}

func TestIsExcludedPath(t *testing.T) {
	tests := []struct {
		name string
		path string
		want bool
	}{
		// Go test files
		{"go test in subdir", "foo/bar_test.go", true},
		{"go test at root", "bar_test.go", true},
		{"go test deeply nested", "a/b/c/d_test.go", true},
		{"go non-test file", "foo/bar.go", false},
		{"go file with test in name", "foo/testutil.go", false},

		// Java test directory
		{"java test dir", "src/test/java/com/example/FooTest.java", true},
		{"java main dir", "src/main/java/com/example/Foo.java", false},

		// Java *Test.java pattern
		{"java Test suffix", "com/example/FooTest.java", true},
		{"java Tests suffix", "com/example/FooTests.java", true},
		{"java non-test", "com/example/Foo.java", false},

		// Kotlin test directory
		{"kotlin test dir", "src/test/kotlin/FooTest.kt", true},
		{"kotlin main dir", "src/main/kotlin/Foo.kt", false},
		{"kotlin scripts test dir", "src/test/kotlin/scripts/FooTest.kts", true},
		{"kotlin scripts main dir", "src/main/kotlin/scripts/Foo.kts", false},

		// F# test files
		{"fsharp Test suffix", "src/Domain/OrderTest.fs", true},
		{"fsharp Test suffix at root", "OrderTest.fs", true},
		{"fsharp non-test", "src/Domain/TestSupport.fs", false},

		// JS/TS test files
		{"js test file", "src/utils.test.js", true},
		{"tsx test file", "src/Component.test.tsx", true},
		{"ts spec file", "src/utils.spec.ts", true},
		{"jsx spec file", "src/App.spec.jsx", true},
		{"ts non-test", "src/utils.ts", false},

		// __tests__ directory
		{"__tests__ dir", "src/__tests__/foo.js", true},
		{"__tests__ nested", "packages/ui/__tests__/Button.test.tsx", true},

		// Python test files. pytest collects both `test_*.py` and `*_test.py` (python_files).
		{"python pytest prefix at root", "test_utils.py", true},
		{"python pytest prefix nested", "app/test_handler.py", true},
		{"python pytest prefix in tests dir", "tests/test_utils.py", true},
		{"python pytest prefix deeply nested", "packages/core/app/test_api.py", true},
		{"python conftest is reviewable", "conftest.py", false},
		{"python nested conftest is reviewable", "tests/unit/conftest.py", false},
		{"python _test suffix", "app/handler_test.py", true},
		{"python test dir", "test/unit/handler_test.py", true},
		{"python tests dir", "tests/unit/handler_test.py", true},
		{"python non-test", "app/handler.py", false},
		// The prefix pattern must not drift into names that merely start with a
		// longer word.
		{"python contest prefix not excluded", "app/contest_utils.py", false},
		{"python attestation name not excluded", "app/attestation.py", false},
		{"python latest name not excluded", "app/latest.py", false},
		{"python test_ prefix other extension", "src/test_helpers.go", false},

		// Ruby spec files
		{"ruby spec file", "app/models/user_spec.rb", true},
		{"ruby spec dir", "spec/models/user_spec.rb", true},
		{"ruby non-spec", "app/models/user.rb", false},

		// Rust test and benchmark files
		{"rust test file", "src/parser_test.rs", true},
		{"rust tests suffix", "src/parser_tests.rs", true},
		{"rust nested tests suffix", "crates/mcp/src/handler_tests.rs", true},
		{"rust module tests.rs", "src/tests.rs", true},
		{"rust nested module tests.rs", "crates/gateway/src/runner/tests.rs", true},
		{"rust integration test at root", "tests/integration.rs", true},
		{"rust integration test in crate", "crates/server/tests/webhook.rs", true},
		{"rust integration test helper mod", "crates/server/tests/common/mod.rs", true},
		{"rust bench at root", "benches/bench_main.rs", true},
		{"rust bench in crate", "crates/core/benches/parse.rs", true},
		{"rust non-test", "src/parser.rs", false},
		{"rust tests prefix helper not excluded", "src/tests_helper.rs", false},
		{"rust test_support not excluded", "src/test_support.rs", false},
		{"rust contest not excluded", "src/contest.rs", false},
		{"rust benches prefix not excluded", "src/benches_util.rs", false},
		{"rust benchmark module not excluded", "src/benchmark.rs", false},

		// C/C++ test and benchmark files: GoogleTest and Chromium suffixes
		// (_test, _unittest), Google Benchmark (_benchmark), and the test/,
		// tests/ and unittests/ trees that CTest, Catch2 and LLVM projects use.
		{"cpp gtest suffix", "absl/strings/str_cat_test.cc", true},
		{"cpp gtest suffix cpp", "src/parser_test.cpp", true},
		{"cpp tests suffix", "src/parser_tests.cxx", true},
		{"cpp chromium unittest suffix", "base/strings/string_util_unittest.cc", true},
		{"cpp google benchmark suffix", "absl/strings/str_cat_benchmark.cc", true},
		{"c test suffix", "lib/list_test.c", true},
		{"c test directory", "test/test_list.c", true},
		{"cpp tests directory", "tests/catch_main.cpp", true},
		{"cpp nested tests directory header", "libfoo/tests/unit/helpers.hpp", true},
		{"c test directory header", "test/support/fake_clock.h", true},
		{"cpp llvm unittests directory", "llvm/unittests/ADT/APIntTest.cpp", true},
		{"cpp benchmarks directory", "benchmarks/bm_parser.cc", true},
		{"c bench directory", "bench/throughput.c", true},
		{"cpp non-test", "src/parser.cc", false},
		{"c non-test", "src/list.c", false},
		{"c header non-test", "include/list.h", false},
		{"cpp contest not excluded", "src/contest.cc", false},
		{"cpp latest not excluded", "src/latest.cpp", false},
		{"c test_support header not excluded", "include/test_support.h", false},
		{"cpp test_support source not excluded", "src/test_support.cc", false},
		{"cpp unittest prefix not excluded", "src/unittest_main.cc", false},
		{"cpp benchmark library source not excluded", "src/benchmark.cc", false},
		{"cpp testing directory not excluded", "src/testing/harness.cc", false},
		{"cpp contest directory not excluded", "src/contest/parser.cc", false},
		{"cpp benchmarking directory not excluded", "src/benchmarking/runner.cpp", false},
		// The directory patterns are extension-scoped so CUDA/HIP kernels kept
		// under tests/ stay reviewable (see the CUDA cases below).
		{"cuda kernel in tests not caught by cpp pattern", "tests/kernels/attention.cu", false},

		// Prisma schemas have no conventional default test-file exclusion.
		{"prisma schema", "prisma/schema.prisma", false},

		{"powershell script", "scripts/Deploy.ps1", false},
		{"powershell module", "modules/Deploy/Deploy.psm1", false},
		{"powershell manifest", "modules/Deploy/Deploy.psd1", false},
		{"pester root", "Deploy.Tests.ps1", false},
		{"pester nested", "tests/unit/Deploy.Tests.ps1", false},
		{"pester uppercase", "tests/unit/DEPLOY.TESTS.PS1", false},
		{"powershell fixture", "tests/fixtures/Deploy.ps1", true},

		// Handlebars/Mustache have no extension-specific test-path convention;
		// generic fixture directories remain excluded.
		{"handlebars fixture", "test/fixtures/card.hbs", true},
		{"mustache fixture", "spec/fixtures/email.mustache", true},
		{"handlebars template in tests directory", "tests/templates/card.hbs", false},
		{"mustache template in test directory", "test/templates/email.mustache", false},

		// Pug has no extension-specific test-path convention;
		// generic fixture directories remain excluded.
		{"pug fixture", "test/fixtures/page.pug", true},
		{"pug template in tests directory", "tests/templates/page.pug", false},
		{"pug template in test directory", "test/templates/page.pug", false},

		// EJS/Liquid/Nunjucks use the shared fixture and dependency exclusions.
		{"ejs fixture", "test/fixtures/card.ejs", true},
		{"ejs vendored template", "vendor/templates/card.ejs", true},
		{"ejs template in tests directory", "tests/templates/card.ejs", false},
		{"ejs application template", "app/views/card.html.ejs", false},
		{"liquid fixture", "test/fixtures/card.liquid", true},
		{"liquid vendored template", "vendor/templates/card.liquid", true},
		{"liquid template in tests directory", "tests/templates/card.liquid", false},
		{"liquid application template", "app/views/card.html.liquid", false},
		{"njk fixture", "test/fixtures/card.njk", true},
		{"njk vendored template", "vendor/templates/card.njk", true},
		{"njk template in tests directory", "tests/templates/card.njk", false},
		{"njk application template", "app/views/card.html.njk", false},

		// HAML/Slim/ERB use the shared fixture and dependency exclusions.
		{"haml fixture", "test/fixtures/card.haml", true},
		{"haml vendored template", "vendor/templates/card.haml", true},
		{"haml template in tests directory", "tests/templates/card.haml", false},
		{"haml application template", "app/views/card.html.haml", false},
		{"slim fixture", "test/fixtures/card.slim", true},
		{"slim vendored template", "vendor/templates/card.slim", true},
		{"slim template in tests directory", "tests/templates/card.slim", false},
		{"slim application template", "app/views/card.html.slim", false},
		{"erb fixture", "test/fixtures/card.erb", true},
		{"erb vendored template", "vendor/templates/card.erb", true},
		{"erb template in tests directory", "tests/templates/card.erb", false},
		{"erb application template", "app/views/card.html.erb", false},

		// HarmonyOS oh_modules and test files
		{"oh_modules root", "oh_modules/some_lib/index.ets", true},
		{"oh_modules nested", "entry/oh_modules/lib/index.ets", true},
		{"ets test file", "entry/src/test/Component.test.ets", true},
		{"ets non-test", "entry/src/main/Component.ets", false},

		// Julia test files
		{"julia test file", "test/runtests.jl", true},
		{"julia test nested", "MyPkg/test/unit/foo.jl", true},
		{"julia non-test", "src/model.jl", false},

		// OCaml test files
		{"ocaml test file", "test/foo_test.ml", true},
		{"ocaml test nested", "lib/test/unit/parser.ml", true},
		{"ocaml non-test", "src/parser.ml", false},

		// Swift test files
		{"swift Tests suffix", "MyAppTests/UserTests.swift", true},
		{"swift Tests suffix nested", "Tests/AppTests/UserTests.swift", true},
		{"swift UITests suffix", "MyAppUITests/LaunchTests.swift", true},
		{"swift Test suffix", "MyAppTests/UserTest.swift", true},
		{"swift Test dir helper", "Tests/AppTests/Mocks/MockService.swift", true},
		{"swift tests dir lowercase", "tests/AppTests/Helpers/Helper.swift", true},
		{"swift non-test", "Sources/App/User.swift", false},
		{"swift helper with test in name", "Sources/App/TestSupport.swift", false},

		// Haskell test files
		{"haskell test directory", "test/Parser.hs", true},
		{"haskell nested test directory", "packages/core/test/unit/Parser.hs", true},
		{"haskell spec file", "src/ParserSpec.hs", true},
		{"haskell root spec file", "ParserSpec.hs", true},
		{"haskell non-test", "src/Parser.hs", false},
		{"lhs test directory", "test/Tutorial.lhs", true},
		{"lhs nested test directory", "packages/core/test/unit/Tutorial.lhs", true},
		{"lhs spec file", "src/ParserSpec.lhs", true},
		{"lhs root spec file", "ParserSpec.lhs", true},
		{"lhs non-test", "src/Tutorial.lhs", false},

		// R test files
		{"r test directory", "tests/parser_test.R", true},
		{"r nested test directory", "packages/core/tests/unit/parser_test.R", true},
		{"r non-test", "src/parser.R", false},
		{"r tests in filename", "src/tests_helper.R", false},

		// Nim test files
		{"nim test directory", "tests/parser_test.nim", true},
		{"nim nested test directory", "packages/core/tests/unit/parser_test.nim", true},
		{"nim non-test", "src/parser.nim", false},
		{"nim tests in filename", "src/tests_helper.nim", false},

		// Nushell test files
		{"nushell tests directory", "tests/parser.nu", true},
		{"nushell nested tests directory", "packages/core/tests/unit/parser.nu", true},
		{"nushell test directory", "test/parser.nu", true},
		{"nushell test prefix", "src/test_parser.nu", true},
		{"nushell test hyphen prefix", "src/test-parser.nu", true},
		{"nushell test suffix", "src/parser_test.nu", true},
		{"nushell non-test", "src/parser.nu", false},
		// Elm test files
		{"elm test directory", "tests/ParserTest.elm", true},
		{"elm nested test directory", "packages/core/tests/unit/ParserTest.elm", true},
		{"elm non-test", "src/Parser.elm", false},
		{"elm tests in filename", "src/TestsHelper.elm", false},
		// Thrift generated output directories
		{"kitex_gen at root", "kitex_gen/api/service.go", true},
		{"kitex_gen nested", "app/rpc/kitex_gen/user/user.go", true},
		{"thrift idl is reviewed", "idl/service.thrift", false},
		{"hand-written generated-ish dir name", "services/generated_client/client.go", false},
		{"gen in package name only", "internal/generator/main.go", false},
		// The kitex_gen pattern is extension-anchored: a colliding directory name
		// must not drop files Thrift never emits (IsExcludedPath has no language dispatch).
		{"kitex_gen holding non-Go file", "kitex_gen/api/schema.json", false},

		// Cap'n Proto generated output files
		{"capnp generated header", "src/schema.capnp.h", true},
		{"capnp generated go", "tunnelrpc/proto/tunnelrpc.capnp.go", true},
		{"capnp generated rust", "src/element_capnp.rs", true},
		{"capnp generated typescript", "src/rpc.capnp.ts", true},
		{"capnp generated python", "schema/addressbook_capnp.py", true},
		{"capnp schema is reviewed", "schema/addressbook.capnp", false},
		{"capnp in filename only", "src/capnp_helpers.go", false},

		// Move build output and test files. The build/ pattern is deliberately
		// scoped by extension: IsExcludedPath applies every pattern to every
		// path with no language dispatch, so a bare "**/build/**" would also
		// drop Java, Gradle, TypeScript and CMake output.
		{"move build dir", "build/mypkg/sources/pool.move", true},
		{"move build vendored dependency", "build/MyPkg/sources/dependencies/Sui/tx_context.move", true},
		{"move tests dir", "tests/pool_tests.move", true},
		{"move tests dir under sources", "sources/trading/tests/market/clearinghouse_test.move", true},
		{"move _tests suffix", "sources/pool_tests.move", true},
		// Singular _test.move is as common as the plural and often lives in
		// sources/ rather than tests/, e.g. aptos-core's
		// move-examples/hello_blockchain/sources/hello_blockchain_test.move.
		{"move _test suffix", "sources/hello_blockchain_test.move", true},
		{"move tests dir at root", "tests/coin.move", true},
		{"move tests dir in nested package", "packages/app/tests/coin.move", true},
		{"move non-test", "sources/pool.move", false},
		{"move non-test in nested package", "packages/app/sources/coin.move", false},
		{"move tests in filename", "sources/tests_helper.move", false},
		{"move build pattern does not catch ts", "frontend/build/index.ts", false},
		{"move build pattern does not catch java", "build/classes/com/example/Foo.java", false},
		{"move build pattern does not catch go", "build/main.go", false},

		// Jsonnet vendored dependencies (written by `jb install`, wiped by `rm -rf vendor`).
		// This used to be extension-scoped to keep vendored Go and PHP sources reviewable.
		// #1494 reversed that on purpose: vendor/ is a dependency directory whatever the
		// language inside it, and those two cases below now expect exclusion. The narrow
		// **/vendor/**/*.{jsonnet,libsonnet} pattern is gone, superseded by **/vendor/**.
		{"jsonnet vendor root", "vendor/github.com/grafana/jsonnet-libs/ksonnet-util/kausal.libsonnet", true},
		{"jsonnet vendor nested dir", "jsonnet/vendor/foo/main.jsonnet", true},
		{"jsonnet non-vendor lib", "lib/config.libsonnet", false},
		{"jsonnet non-vendor env", "environments/prod/main.jsonnet", false},
		{"go under vendor", "vendor/github.com/pkg/errors/errors.go", true},
		{"php under vendor", "vendor/monolog/monolog/src/Logger.php", true},
		// Zig test files
		{"zig test directory", "test/parser.zig", true},
		{"zig nested test directory", "src/test/unit/parser.zig", true},
		{"zig _test suffix", "src/parser_test.zig", true},
		{"zig non-test", "src/parser.zig", false},
		{"zig test in filename", "src/testutil.zig", false},
		// Solidity/Vyper vendored deps and tests
		{"solidity foundry lib", "lib/forge-std/src/Test.sol", true},
		{"solidity vendored openzeppelin", "lib/openzeppelin-contracts/contracts/token/ERC20/ERC20.sol", true},
		{"solidity foundry test file", "test/Counter.t.sol", true},
		{"solidity test file beside source", "src/Vault.t.sol", true},
		// Test helpers and mocks carry no .t.sol suffix, so the directory patterns carry them.
		{"solidity test helper", "test/utils/BaseTest.sol", true},
		{"solidity nested test dir", "pkg/core/test/foundry/utils/BaseTest.sol", true},
		{"solidity tests dir helper", "tests/extensions/TestBase.sol", true},
		{"solidity test mock", "contracts/test/ERC20TestToken.sol", true},
		{"vyper tests directory", "tests/mocks/erc20_mock.vy", true},
		{"vyper test directory", "test/mocks/oracle_mock.vy", true},
		// lib/**/*.sol is root-anchored on purpose: a project's own lib/ dir is real source.
		{"solidity own lib dir", "src/lib/Math.sol", false},
		{"solidity own nested lib dir", "contracts/lib/SafeMath.sol", false},
		{"solidity non-root lib dir", "packages/foo/lib/forge-std/src/Test.sol", false},
		{"solidity non-test", "src/Counter.sol", false},
		{"solidity test in filename only", "src/TestHelper.sol", false},
		{"solidity deploy script", "script/Deploy.s.sol", false},
		{"vyper non-test", "src/token.vy", false},
		{"vyper test in filename only", "src/test_helpers.vy", false},

		// CUDA/HIP kernels have no conventional default test-file exclusion:
		// PyTorch, CUTLASS and ROCm put kernels under both tests/ and test/,
		// and many projects keep production kernels there too, so an
		// extension-scoped pattern would drop real source. Generic fixture
		// directories remain excluded.
		{"cuda kernel in a tests directory", "tests/kernels/softmax.cu", false},
		{"cuda header in a test directory", "kernels/test/attention.cuh", false},
		{"hip kernel in a tests directory", "tests/kernels/hip_softmax.hip", false},
		{"cuda kernel in testdata", "kernels/testdata/ref.cu", true},
		{"cuda kernel under vendor", "third_party/cutlass/vendor/softmax.cu", true},
		// Shader languages have no conventional default test-file exclusion.
		{"glsl shader", "shaders/fragment.glsl", false},
		{"hlsl shader", "shaders/lighting.hlsl", false},
		{"wgsl shader", "shaders/compute.wgsl", false},
		{"metal shader", "shaders/blur.metal", false},
		// Clojure test files, compiler output and tool-owned cache directories
		{"clojure test directory", "test/myapp/core_test.clj", true},
		{"cljs nested test directory", "modules/ui/test/myapp/view_test.cljs", true},
		{"cljc test suffix", "src/myapp/util_test.cljc", true},
		{"cljs compiled bundle", "resources/public/js/compiled/app.js", true},
		{"cljs compiled stdlib copy", "resources/public/js/compiled/out/cljs/core.cljs", true},
		{"cljs analysis cache", "resources/public/js/compiled/out/cljs/core.cljs.cache.edn", true},
		{"cljs compiled under a subproject", "example/resources/public/js/compiled/example.js", true},
		{"clojure cpcache", ".cpcache/launchpad.edn", true},
		{"shadow-cljs cache", ".shadow-cljs/builds/app/release/bundle-info.edn", true},
		{"clojure non-test", "src/myapp/core.clj", false},
		{"clojure test in filename prefix", "src/myapp/test_helpers.clj", false},
		{"hand-written js beside the compiled output", "resources/public/js/app/analytics.js", false},

		// Snapshot files
		{"jest snapshot dir", "src/__snapshots__/App.test.js.snap", true},
		{"snap file", "src/components/Button.snap", true},
		{"snap deeply nested", "packages/ui/src/__snapshots__/util.snap", true},

		// Test data directories
		{"testdata go", "internal/parser/testdata/input.json", true},
		{"testdata nested", "pkg/a/b/testdata/golden.txt", true},
		{"fixtures dir", "test/fixtures/sample.json", true},
		{"fixtures nested", "spec/fixtures/users.yml", true},

		// Jupyter autosave checkpoints (duplicate copies of the real notebook)
		{"ipynb checkpoint at root", ".ipynb_checkpoints/analysis-checkpoint.ipynb", true},
		{"ipynb checkpoint nested", "notebooks/eda/.ipynb_checkpoints/eda-checkpoint.ipynb", true},
		{"ipynb outside checkpoints", "notebooks/eda/eda.ipynb", false},
		{"ipynb checkpoints without dot", "notebooks/ipynb_checkpoints/eda.ipynb", false},

		// Generated code
		{"generated go", "api/types.generated.go", true},
		{"generated ts", "src/graphql/schema.generated.ts", true},
		{"gen go", "proto/message.gen.go", true},
		{"pb go", "api/v1/service.pb.go", true},
		{"pb cc", "proto/message.pb.cc", true},
		{"pb h", "proto/message.pb.h", true},

		// Non-matches for new patterns
		{"snapshots in name", "src/snapshots/util.ts", false},
		{"testdata in filename", "src/testdata.go", false},
		{"fixtures in filename", "src/fixtures.ts", false},
		{"generated not dotted", "src/generated/code.go", false},
		{"gen not suffix", "src/gen/util.go", false},
		{"pb not suffix", "src/pb/client.go", false},

		// Hardware Description Language testbenches (Verilog/SystemVerilog/VHDL).
		// Conventional testbench naming: tb_<name> prefix or <name>_tb suffix.
		{"verilog tb_ prefix", "rtl/tb_counter.v", true},
		{"systemverilog tb_ prefix", "rtl/tb_alu.sv", true},
		{"vhdl tb_ prefix", "rtl/tb_fifo.vhd", true},
		{"vhdl tb_ prefix vhdl ext", "rtl/tb_fifo.vhdl", true},
		{"verilog _tb suffix", "rtl/counter_tb.v", true},
		{"systemverilog _tb suffix", "rtl/alu_tb.sv", true},
		{"vhdl _tb suffix", "rtl/fifo_tb.vhd", true},
		{"vhdl _tb suffix vhdl ext", "rtl/fifo_tb.vhdl", true},
		{"verilog tb_ prefix at root", "tb_top.v", true},
		{"verilog _tb suffix at root", "top_tb.v", true},
		{"verilog non-testbench source", "rtl/counter.v", false},
		{"systemverilog non-testbench source", "rtl/alu.sv", false},
		{"vhdl non-testbench source", "rtl/fifo.vhd", false},
		{"vhdl non-testbench source vhdl ext", "rtl/fifo.vhdl", false},
		{"hdl tb without underscore not excluded", "rtl/tbench.v", false},
		{"hdl tb substring mid-name not excluded", "rtl/outbound.v", false},

		// Dependency directories and build output (#1494). Files inside these
		// carry ordinary .js/.ts/.json/.css extensions, so the extension gate
		// passes them through and only a path pattern stops them. The real case
		// that prompted this: extensions/frontend/node_modules was committed
		// once, and from then on git diff stopped consulting .gitignore for it,
		// so a single review picked up 389 files.
		{"node_modules at root", "node_modules/left-pad/index.js", true},
		{"node_modules nested in a workspace", "extensions/frontend/node_modules/@babel/core/lib/index.js", true},
		{"node_modules nested at depth", "a/b/c/d/node_modules/pkg/dist/index.js", true},
		{"bower_components", "bower_components/jquery/dist/jquery.js", true},
		{"pnpm store", ".pnpm-store/v3/files/00/abc.js", true},
		{"yarn unplugged", ".yarn/unplugged/pkg-npm-1.0.0/node_modules/pkg/index.js", true},
		{"yarn sdks", ".yarn/sdks/typescript/lib/tsc.js", true},
		{"yarn pnp loader", ".pnp.cjs", true},
		{"npm lockfile", "package-lock.json", true},
		{"npm lockfile in a package", "packages/ui/package-lock.json", true},
		{"pnpm lockfile", "pnpm-lock.yaml", true},
		{"npm shrinkwrap", "npm-shrinkwrap.json", true},
		{"minified js", "web/static/app.min.js", true},
		{"minified css", "web/static/app.min.css", true},
		{"dist output", "web/dist/main.js", true},
		{"next build cache", ".next/static/chunks/main.js", true},
		{"nuxt build output", ".nuxt/dist/client/app.js", true},
		{"sveltekit generated", ".svelte-kit/generated/root.js", true},
		{"astro generated types", ".astro/types.d.ts", true},
		{"turbo cache", ".turbo/daemon/log.json", true},
		{"angular cli cache", ".angular/cache/17.0.0/vite/deps/index.js", true},
		{"parcel cache", ".parcel-cache/index.js", true},
		{"docusaurus build cache", ".docusaurus/registry.js", true},
		{"vendored go", "api/vendor/github.com/pkg/errors/errors.go", true},
		{"bundler vendored gems", ".bundle/ruby/3.2.0/gems/rails/lib/rails.rb", true},
		{"cargo or maven target", "target/debug/build/foo/out.rs", true},
		{"gradle cache", ".gradle/caches/modules-2/init.gradle.kts", true},
		{"python bytecode cache", "svc/__pycache__/mod.py", true},
		{"python dot venv", ".venv/lib/python3.11/site-packages/foo/bar.py", true},
		{"python bare venv", "venv/lib/python3.11/site-packages/foo/bar.py", true},
		{"python site-packages anywhere", "env/lib/site-packages/requests/api.py", true},
		{"python egg-info", "src/mypkg.egg-info/PKG-INFO", true},
		{"tox env", ".tox/py311/lib/python3.11/x.py", true},
		{"mypy cache", ".mypy_cache/3.11/foo.json", true},
		{"pytest cache", ".pytest_cache/v/cache/lastfailed", true},
		{"ruff cache", ".ruff_cache/content.json", true},
		{"cocoapods", "ios/Pods/Firebase/Core/FIRApp.m", true},
		{"carthage", "Carthage/Build/iOS/Alamofire.swift", true},
		{"swiftpm build dir", ".build/checkouts/swift-nio/Sources/NIO/Channel.swift", true},
		{"dotnet obj", "src/Api/obj/Debug/net8.0/Api.AssemblyInfo.cs", true},
		{"dart tool", ".dart_tool/package_config.json", true},
		{"terraform modules", "infra/.terraform/modules/vpc/main.tf", true},
		{"terraform lockfile", "infra/.terraform.lock.hcl", true},
		{"haskell stack work", ".stack-work/dist/x/Main.hs", true},
		{"coverage report", "coverage/lcov-report/index.js", true},

		// Lookalikes: a directory pattern must match a whole path segment, not
		// a prefix of one, or these ordinary sources disappear from review.
		{"distribution is not dist", "src/distribution/index.js", false},
		{"objects is not obj", "src/objects/model.ts", false},
		{"targeting is not target", "app/targeting/rules.go", false},
		{"vendors is not vendor", "src/vendors/stripe.ts", false},
		{"podsmith is not Pods", "ios/podsmith/Helper.swift", false},
		{"venvironment is not venv", "tools/venvironment/setup.py", false},
		{"coverages is not coverage", "app/coverages/report.ts", false},
		{"coverage as a domain dir is reviewed", "src/coverage/plan.ts", false},
		{"node_modules in a filename", "src/node_modules_helper.ts", false},
		{"min in a filename is not minified", "src/minified.ts", false},
		{"lockfile lookalike", "src/package-lock-utils.ts", false},
		// #1494 leaves these two out on purpose: plenty of projects keep
		// hand-written sources in them, including this repository's bin/ocr.js.
		{"bin is reviewed", "bin/ocr.js", false},
		{"build is reviewed", "build/index.js", false},

		// Case insensitive
		{"case insensitive go", "Foo/Bar_Test.go", true},
		{"case insensitive java", "com/FooTEST.java", true},
		{"case insensitive java all caps", "COM/FOOTEST.JAVA", true},
		{"case insensitive java snake suffix", "com/foo_test.java", true},
		{"java bare Test file", "com/Test.java", true},

		// A capitalized suffix pattern (*Test, *Tests, *Spec) names a word, so it
		// must start a new word of the file name, not end a longer one. Matching
		// stays case-insensitive, so only the letter case at the boundary decides.
		{"java contest not excluded", "com/example/Contest.java", false},
		{"java backtest not excluded", "com/example/Backtest.java", false},
		{"java latest not excluded", "com/example/Latest.java", false},
		{"java contests not excluded", "com/example/Contests.java", false},
		{"java lowercase contest not excluded", "com/example/contest.java", false},
		{"java contest in test dir still excluded", "src/test/java/com/example/Contest.java", true},
		{"java camel test after a longer word", "com/example/LatestTest.java", true},
		{"swift contest not excluded", "Sources/App/Contest.swift", false},
		{"swift latest not excluded", "Sources/App/Latest.swift", false},
		{"swift camel tests after a longer word", "AppTests/LatestTests.swift", true},
		{"fsharp contest not excluded", "src/Domain/Contest.fs", false},
		{"fsharp backtest not excluded", "src/Domain/Backtest.fs", false},
		{"haskell aspec not excluded", "src/Aspec.hs", false},
		{"lhs inspec not excluded", "src/Inspec.lhs", false},
		{"haskell spec after digit", "src/Parser2Spec.hs", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsExcludedPath(tt.path); got != tt.want {
				t.Errorf("IsExcludedPath(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestCamelWordTail(t *testing.T) {
	tests := []struct {
		pattern string
		want    string
	}{
		{"**/*Test.java", "Test.java"},
		{"**/*Spec.lhs", "Spec.lhs"},
		{"*Tests.swift", "Tests.swift"},
		{"**/*_test.go", ""},
		{"**/*.test.{js,jsx,ts,tsx}", ""},
		{"**/Tests/**/*.swift", ""},
		{"**/Pods/**", ""},
		{"**/test_*.py", ""},
		{"**/*Test.{kt,kts}", ""},
		{"**/*", ""},
	}
	for _, tt := range tests {
		if got := camelWordTail(tt.pattern); got != tt.want {
			t.Errorf("camelWordTail(%q) = %q, want %q", tt.pattern, got, tt.want)
		}
	}
}

// TestDefaultPatternsKeepWordBoundary guards against a capitalized suffix
// pattern that camelWordTail cannot parse, such as "*Test.{kt,kts}": it would
// fall back to plain lowercase matching and exclude names like Contest.kt.
func TestDefaultPatternsKeepWordBoundary(t *testing.T) {
	var raw []string
	if err := json.Unmarshal(excludeData, &raw); err != nil {
		t.Fatal(err)
	}
	for _, p := range raw {
		tail, ok := strings.CutPrefix(baseName(p), "*")
		if !ok || tail == "" || tail[0] < 'A' || tail[0] > 'Z' {
			continue
		}
		if camelWordTail(p) == "" {
			t.Errorf("default exclude pattern %q starts its file name with a capitalized word but has no word boundary check", p)
		}
	}
}
