package speechfiles

import (
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/bezmoradi/t2/internal/transcription"
)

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

const (
	neuralModelName    = "parakeet-tdt-0.6b-v2-coreml"
	neuralModelBaseURL = "https://huggingface.co/FluidInference/parakeet-tdt-0.6b-v2-coreml/resolve/ee09c569f73759e6d44c9bd16766f477b2b36d39/"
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

var neuralModelFiles = map[string]download{
	"Preprocessor.mlmodelc/analytics/coremldata.bin":  {neuralModelBaseURL + "Preprocessor.mlmodelc/analytics/coremldata.bin", "03ab3c1327a054c54c07a40325db967ec574f2c91dcc8192bfa44aa561bcf2d8", 243},
	"Preprocessor.mlmodelc/coremldata.bin":            {neuralModelBaseURL + "Preprocessor.mlmodelc/coremldata.bin", "d88ea1fc349459c9e100d6a96688c5b29a1f0d865f544be103001724b986b6d6", 494},
	"Preprocessor.mlmodelc/metadata.json":             {neuralModelBaseURL + "Preprocessor.mlmodelc/metadata.json", "fb16c581ff5e1b962e7cb2181ed892cd32f9f84c12b6e80ff3e089f28e35bcbb", 2974},
	"Preprocessor.mlmodelc/model.mil":                 {neuralModelBaseURL + "Preprocessor.mlmodelc/model.mil", "3e06d16fd061294c8a75be68c43a3b1ed1f593d4a9c35249e9cdbccadc59721e", 27166},
	"Preprocessor.mlmodelc/weights/weight.bin":        {neuralModelBaseURL + "Preprocessor.mlmodelc/weights/weight.bin", "a5f7df6c7f47147ae9486fe18cc7792f9a44d093ec3c6a11e91ef2dc363c48dc", 298880},
	"Encoder.mlmodelc/analytics/coremldata.bin":       {neuralModelBaseURL + "Encoder.mlmodelc/analytics/coremldata.bin", "42e638870d73f26b332918a3496ce36793fbb413a81cbd3d16ba01328637a105", 243},
	"Encoder.mlmodelc/coremldata.bin":                 {neuralModelBaseURL + "Encoder.mlmodelc/coremldata.bin", "4def7aa848599ad0e17a8b9a982edcdbf33cf92e1f4b798de32e2ca0bc74b030", 485},
	"Encoder.mlmodelc/metadata.json":                  {neuralModelBaseURL + "Encoder.mlmodelc/metadata.json", "58222fbc48c13c49d9715567803cd50cb9c23e4360462e0f8ffcea59a2c73c63", 2926},
	"Encoder.mlmodelc/model.mil":                      {neuralModelBaseURL + "Encoder.mlmodelc/model.mil", "ed7b19156ca29fa7dfd6891deb9fda4b0e8893f68597c985d135736546a43808", 959769},
	"Encoder.mlmodelc/weights/weight.bin":             {neuralModelBaseURL + "Encoder.mlmodelc/weights/weight.bin", "4adc7ad44f9d05e1bffeb2b06d3bb02861a5c7602dff63a6b494aed3bf8a6c3e", 445187200},
	"Decoder.mlmodelc/analytics/coremldata.bin":       {neuralModelBaseURL + "Decoder.mlmodelc/analytics/coremldata.bin", "46de1a6fe2e49d19a2125bc91acf020df7f2aea84ba821532aade8427a440b05", 243},
	"Decoder.mlmodelc/coremldata.bin":                 {neuralModelBaseURL + "Decoder.mlmodelc/coremldata.bin", "d200ca07694a347f6d02a3886a062ae839831e094e443222f2e48a14945966a8", 554},
	"Decoder.mlmodelc/metadata.json":                  {neuralModelBaseURL + "Decoder.mlmodelc/metadata.json", "90a279b822496316458febc0ce761ab05954fadd9d66aa97bea077a35fc8f2b2", 3427},
	"Decoder.mlmodelc/model.mil":                      {neuralModelBaseURL + "Decoder.mlmodelc/model.mil", "7b95a5a6b672c652000348a67b6d4d92bb8e176b978c6666fe73c28a4d7ec579", 13106},
	"Decoder.mlmodelc/weights/weight.bin":             {neuralModelBaseURL + "Decoder.mlmodelc/weights/weight.bin", "27d26890221d82322c1092fd99d7b40578e435d5cf4b83c887c42603caf97aba", 14429952},
	"JointDecision.mlmodelc/analytics/coremldata.bin": {neuralModelBaseURL + "JointDecision.mlmodelc/analytics/coremldata.bin", "f1183ba213bb94a918c8d2cad19ab045320618f97f6ca662245b3936d7b090f7", 243},
	"JointDecision.mlmodelc/coremldata.bin":           {neuralModelBaseURL + "JointDecision.mlmodelc/coremldata.bin", "e2c6752f1c8cf2d3f6f26ec93195c9bfa759ad59edf9f806696a138154f96f11", 534},
	"JointDecision.mlmodelc/metadata.json":            {neuralModelBaseURL + "JointDecision.mlmodelc/metadata.json", "ba8d309417b9acd4a175fdb15687de6a941db2f5b06666a60e7cf3cc8e2d3c3c", 2936},
	"JointDecision.mlmodelc/model.mil":                {neuralModelBaseURL + "JointDecision.mlmodelc/model.mil", "93bf82042235127cb81ab537dcae47a1c2e7e242ce4ffdaf772981b45eedc4f0", 9722},
	"JointDecision.mlmodelc/weights/weight.bin":       {neuralModelBaseURL + "JointDecision.mlmodelc/weights/weight.bin", "ca22a65903a05e64137677da608077578a8606090a598abf4875fa6199aaa19d", 3453388},
	"parakeet_vocab.json":                             {neuralModelBaseURL + "parakeet_vocab.json", "57019fe3c745772ca83a1b048a4bb951cd51329504ea33d4d83316b96e279a97", 18762},
}

func platform() string { return runtime.GOOS + "/" + runtime.GOARCH }

type Set struct {
	Description string

	archive    download
	libraries  []string
	modelName  string
	modelFiles map[string]download
}

func ForThisComputer() (Set, error) {
	if transcription.NeuralEngineSupported() {
		return Set{
			Description: "speech model (NVIDIA Parakeet TDT 0.6B v2, English only, for the Neural Engine)",
			modelName:   neuralModelName,
			modelFiles:  neuralModelFiles,
		}, nil
	}
	build, supported := engineBuilds[platform()]
	if !supported {
		return Set{}, fmt.Errorf("t2 can't transcribe on %s", platform())
	}
	return Set{
		Description: "speech engine (sherpa-onnx) and model (NVIDIA Parakeet TDT 0.6B v2, English only)",
		archive:     build.archive,
		libraries:   build.libraries,
		modelName:   modelName,
		modelFiles:  modelFiles,
	}, nil
}

func (s Set) needsEngine() bool { return len(s.libraries) > 0 }

func (s Set) folderNames() []string {
	if s.needsEngine() {
		return []string{engineName, s.modelName}
	}
	return []string{s.modelName}
}

func (s Set) totalBytes() int64 {
	total := s.archive.bytes
	for file := range maps.Values(s.modelFiles) {
		total += file.bytes
	}
	return total
}

func (s Set) modelPaths() []string { return slices.Sorted(maps.Keys(s.modelFiles)) }

func (s Set) transcriptionModel(folder string) transcription.Model {
	model := filepath.Join(folder, s.modelName)
	if !s.needsEngine() {
		return transcription.NeuralEngineModel(model)
	}
	return transcription.SherpaOnnxModel(transcription.SherpaOnnxFiles{
		Library: filepath.Join(folder, engineName, s.libraries[0]),
		Encoder: filepath.Join(model, encoderFile),
		Decoder: filepath.Join(model, decoderFile),
		Joiner:  filepath.Join(model, joinerFile),
		Tokens:  filepath.Join(model, tokensFile),
	})
}
