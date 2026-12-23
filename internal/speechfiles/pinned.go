package speechfiles

import "runtime"

const (
	engineName    = "sherpa-onnx-2.0.4"
	engineBaseURL = "https://github.com/k2-fsa/sherpa-onnx/releases/download/v2.0.4/"

	modelName    = "parakeet-tdt-0.6b-v2-int8"
	modelBaseURL = "https://huggingface.co/csukuangfj/sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8/resolve/84b478d541cdbf0c296a7ab5f1e20a6f8f998114/"

	encoderFile = "encoder.int8.onnx"
	decoderFile = "decoder.int8.onnx"
	joinerFile  = "joiner.int8.onnx"
	tokensFile  = "tokens.txt"
)

type download struct {
	url    string
	sha256 string
	bytes  int64
}

type engineBuild struct {
	archive   download
	libraries []string
}

var (
	linuxLibraries = []string{"libsherpa-onnx-c-api.so", "libonnxruntime.so"}
	macLibraries   = []string{"libsherpa-onnx-c-api.dylib", "libonnxruntime.dylib"}
)

var engineBuilds = map[string]engineBuild{
	"linux/amd64": {
		archive:   download{engineBaseURL + "sherpa-onnx-v2.0.4-linux-x64-shared-lib.tar.bz2", "aa6c181dc00285bb56ad0c9d7dcce77e536d44e265f96cb87da29cc8761ab242", 10803890},
		libraries: linuxLibraries,
	},
	"linux/arm64": {
		archive:   download{engineBaseURL + "sherpa-onnx-v2.0.4-linux-aarch64-shared-cpu-lib.tar.bz2", "1d2aa0aa974438cca101bb7cbf54995bf305ac0f6992d058f2b3fe29b5c2008c", 13572156},
		libraries: linuxLibraries,
	},
	"darwin/amd64": {
		archive:   download{engineBaseURL + "sherpa-onnx-v2.0.4-osx-x64-shared-lib.tar.bz2", "eeec93f462987619adfa83799fecf81c7a919566909948f2bbfc241fba706397", 11005587},
		libraries: macLibraries,
	},
	"darwin/arm64": {
		archive:   download{engineBaseURL + "sherpa-onnx-v2.0.4-osx-arm64-shared-lib.tar.bz2", "9a4eed2cc5315d1de1edd5bba8c826605f1c2e319410c50c900f1b5df172751c", 9616335},
		libraries: macLibraries,
	},
}

var modelFiles = map[string]download{
	encoderFile: {modelBaseURL + encoderFile, "92a10bd9c23936ea0566c29f963bc57c2a5df4261b6a8921c39abea66557ca8b", 652282309},
	decoderFile: {modelBaseURL + decoderFile, "4d097bae3bac5c96018d5293ba39f1b657296102b142affda40378f38b020f41", 7257753},
	joinerFile:  {modelBaseURL + joinerFile, "77a29f3e5ac7d37074e0af465391b80f314015d5b97f0f90c6c7767f1d56f428", 1739080},
	tokensFile:  {modelBaseURL + tokensFile, "ec182b70dd42113aff6c5372c75cac58c952443eb22322f57bbd7f53977d497d", 9384},
}

func platform() string { return runtime.GOOS + "/" + runtime.GOARCH }
