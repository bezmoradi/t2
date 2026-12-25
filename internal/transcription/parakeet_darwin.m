//go:build darwin && cgo && arm64

#import <CoreML/CoreML.h>
#import <Foundation/Foundation.h>
#include <string.h>

#include "parakeet_darwin.h"

enum {
	kWindowSamples = 240000,
	kEncoderWidth = 1024,
	kDecoderLayers = 2,
	kDecoderWidth = 640,
	kBlankToken = 1024,
	kMostTokensPerFrame = 10,
};

static const NSOperatingSystemVersion kFirstSupportedMacOS = {14, 0, 0};

typedef struct {
	int32_t token;
	int32_t framesToSkip;
} T2Decision;

@interface T2Parakeet : NSObject
@end

@implementation T2Parakeet {
	MLModel *_preprocessor;
	MLModel *_encoder;
	MLModel *_decoder;
	MLModel *_joint;
}

static MLModel *t2_model(NSURL *folder, NSString *name, MLComputeUnits units, NSError **error) {
	MLModelConfiguration *configuration = [[MLModelConfiguration alloc] init];
	configuration.computeUnits = units;
	NSURL *url = [folder URLByAppendingPathComponent:[name stringByAppendingString:@".mlmodelc"]];
	return [MLModel modelWithContentsOfURL:url configuration:configuration error:error];
}

- (instancetype)initWithFolder:(NSURL *)folder error:(NSError **)error {
	self = [super init];
	if (self == nil) {
		return nil;
	}
	_preprocessor = t2_model(folder, @"Preprocessor", MLComputeUnitsCPUOnly, error);
	if (_preprocessor == nil) {
		return nil;
	}
	_encoder = t2_model(folder, @"Encoder", MLComputeUnitsCPUAndNeuralEngine, error);
	if (_encoder == nil) {
		return nil;
	}
	_decoder = t2_model(folder, @"Decoder", MLComputeUnitsCPUOnly, error);
	if (_decoder == nil) {
		return nil;
	}
	_joint = t2_model(folder, @"JointDecision", MLComputeUnitsCPUOnly, error);
	return _joint == nil ? nil : self;
}

static MLMultiArray *t2_zeros(NSArray<NSNumber *> *shape, MLMultiArrayDataType type, NSError **error) {
	MLMultiArray *array = [[MLMultiArray alloc] initWithShape:shape dataType:type error:error];
	[array getMutableBytesWithHandler:^(void *bytes, NSInteger size, NSArray<NSNumber *> *strides) {
		(void)strides;
		memset(bytes, 0, (size_t)size);
	}];
	return array;
}

static MLMultiArray *t2_int(NSArray<NSNumber *> *shape, int32_t value, NSError **error) {
	MLMultiArray *array = t2_zeros(shape, MLMultiArrayDataTypeInt32, error);
	array[0] = @(value);
	return array;
}

static id<MLFeatureProvider> t2_run(MLModel *model, NSDictionary<NSString *, MLMultiArray *> *inputs, NSError **error) {
	MLDictionaryFeatureProvider *features = [[MLDictionaryFeatureProvider alloc] initWithDictionary:inputs error:error];
	return features == nil ? nil : [model predictionFromFeatures:features error:error];
}

static MLMultiArray *t2_output(id<MLFeatureProvider> outputs, NSString *name) {
	return [outputs featureValueForName:name].multiArrayValue;
}

static void t2_copy_frame(MLMultiArray *encoded, int frame, MLMultiArray *into) {
	NSInteger betweenChannels = encoded.strides[1].integerValue;
	NSInteger betweenFrames = encoded.strides[2].integerValue;
	[encoded getBytesWithHandler:^(const void *from, NSInteger size) {
		(void)size;
		const float *source = (const float *)from + frame * betweenFrames;
		[into getMutableBytesWithHandler:^(void *to, NSInteger intoSize, NSArray<NSNumber *> *strides) {
			(void)intoSize;
			NSInteger betweenCopied = strides[1].integerValue;
			for (NSInteger channel = 0; channel < kEncoderWidth; channel++) {
				((float *)to)[channel * betweenCopied] = source[channel * betweenChannels];
			}
		}];
	}];
}

- (id<MLFeatureProvider>)encode:(const float *)samples count:(int)count error:(NSError **)error {
	MLMultiArray *audio = t2_zeros(@[ @1, @(kWindowSamples) ], MLMultiArrayDataTypeFloat32, error);
	MLMultiArray *length = t2_int(@[ @1 ], count, error);
	if (audio == nil || length == nil) {
		return nil;
	}
	[audio getMutableBytesWithHandler:^(void *bytes, NSInteger size, NSArray<NSNumber *> *strides) {
		(void)size;
		NSInteger betweenSamples = strides[1].integerValue;
		for (NSInteger sample = 0; sample < count; sample++) {
			((float *)bytes)[sample * betweenSamples] = samples[sample];
		}
	}];
	id<MLFeatureProvider> sound = t2_run(_preprocessor, @{@"audio_signal" : audio, @"audio_length" : length}, error);
	if (sound == nil) {
		return nil;
	}
	return t2_run(_encoder, @{@"mel" : t2_output(sound, @"mel"), @"mel_length" : t2_output(sound, @"mel_length")}, error);
}

- (id<MLFeatureProvider>)predictAfter:(int32_t)token
                               hidden:(MLMultiArray *)hidden
                                 cell:(MLMultiArray *)cell
                                error:(NSError **)error {
	MLMultiArray *target = t2_int(@[ @1, @1 ], token, error);
	MLMultiArray *length = t2_int(@[ @1 ], 1, error);
	if (target == nil || length == nil) {
		return nil;
	}
	return t2_run(_decoder, @{@"targets" : target, @"target_length" : length, @"h_in" : hidden, @"c_in" : cell}, error);
}

- (BOOL)decide:(T2Decision *)decision
         frame:(MLMultiArray *)frame
    prediction:(id<MLFeatureProvider>)prediction
         error:(NSError **)error {
	id<MLFeatureProvider> decided =
	    t2_run(_joint, @{@"encoder_step" : frame, @"decoder_step" : t2_output(prediction, @"decoder")}, error);
	if (decided == nil) {
		return NO;
	}
	decision->token = t2_output(decided, @"token_id")[0].intValue;
	decision->framesToSkip = t2_output(decided, @"duration")[0].intValue;
	return YES;
}

- (int)transcribe:(const float *)samples
            count:(int)count
           tokens:(int32_t *)tokens
         capacity:(int)capacity
            error:(NSError **)error {
	id<MLFeatureProvider> encoding = [self encode:samples count:count error:error];
	if (encoding == nil) {
		return -1;
	}
	MLMultiArray *encoded = t2_output(encoding, @"encoder");
	int frames = t2_output(encoding, @"encoder_length")[0].intValue;

	NSArray<NSNumber *> *stateShape = @[ @(kDecoderLayers), @1, @(kDecoderWidth) ];
	MLMultiArray *hidden = t2_zeros(stateShape, MLMultiArrayDataTypeFloat32, error);
	MLMultiArray *cell = t2_zeros(stateShape, MLMultiArrayDataTypeFloat32, error);
	MLMultiArray *current = t2_zeros(@[ @1, @(kEncoderWidth), @1 ], MLMultiArrayDataTypeFloat32, error);
	if (hidden == nil || cell == nil || current == nil) {
		return -1;
	}
	id<MLFeatureProvider> prediction = [self predictAfter:kBlankToken hidden:hidden cell:cell error:error];

	int found = 0;
	int foundInFrame = 0;
	int frame = 0;
	while (frame < frames && found < capacity) {
		T2Decision decision;
		t2_copy_frame(encoded, frame, current);
		if (prediction == nil || ![self decide:&decision frame:current prediction:prediction error:error]) {
			return -1;
		}
		BOOL isBlank = decision.token == kBlankToken;
		if (!isBlank) {
			tokens[found++] = decision.token;
			foundInFrame++;
			prediction = [self predictAfter:decision.token
			                         hidden:t2_output(prediction, @"h_out")
			                           cell:t2_output(prediction, @"c_out")
			                          error:error];
		}
		BOOL mustMoveOn = isBlank || foundInFrame >= kMostTokensPerFrame;
		int skip = mustMoveOn ? MAX(decision.framesToSkip, 1) : decision.framesToSkip;
		if (skip > 0) {
			frame += skip;
			foundInFrame = 0;
		}
	}
	return prediction == nil ? -1 : found;
}

@end

static char *t2_message(NSError *error) {
	return strdup(error == nil ? "Core ML gave no reason" : error.localizedDescription.UTF8String);
}

bool t2_neural_engine_supported(void) {
	return [NSProcessInfo.processInfo isOperatingSystemAtLeastVersion:kFirstSupportedMacOS];
}

void *t2_parakeet_load(const char *folder, char **error) {
	@autoreleasepool {
		NSError *failure = nil;
		T2Parakeet *parakeet = [[T2Parakeet alloc] initWithFolder:[NSURL fileURLWithPath:@(folder)] error:&failure];
		if (parakeet == nil) {
			*error = t2_message(failure);
			return NULL;
		}
		return (void *)CFBridgingRetain(parakeet);
	}
}

int t2_parakeet_transcribe(void *parakeet, const float *samples, int count,
                           int32_t *tokens, int capacity, char **error) {
	if (count > kWindowSamples) {
		*error = strdup("the audio is longer than the speech model takes at once");
		return -1;
	}
	@autoreleasepool {
		NSError *failure = nil;
		int found = [(__bridge T2Parakeet *)parakeet transcribe:samples
		                                                  count:count
		                                                 tokens:tokens
		                                               capacity:capacity
		                                                  error:&failure];
		if (found < 0) {
			*error = t2_message(failure);
		}
		return found;
	}
}
