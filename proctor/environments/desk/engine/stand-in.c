#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#define SCRIPT "/home/desk/engine/script"
#define STARTED "/home/desk/engine/started"
#define FINISHED "/home/desk/engine/finished"
#define LINE_BYTES 4096

struct stream {
	int has_no_result;
	char text[LINE_BYTES];
};

struct result {
	const char *text;
};

static int count_lines(const char *path) {
	FILE *f = fopen(path, "r");
	int lines = 0;
	int c;
	if (f == NULL) return 0;
	while ((c = fgetc(f)) != EOF) lines += c == '\n';
	fclose(f);
	return lines;
}

static void append(const char *path, long value) {
	FILE *f = fopen(path, "a");
	if (f == NULL) abort();
	fprintf(f, "%ld\n", value);
	fclose(f);
}

static int next_answer(const char *prefix, int index, char *line) {
	FILE *f = fopen(SCRIPT, "r");
	char candidate[LINE_BYTES];
	int seen = 0;
	line[0] = 0;
	if (f == NULL) return 0;
	while (fgets(candidate, sizeof candidate, f) != NULL) {
		candidate[strcspn(candidate, "\n")] = 0;
		int loads = strncmp(candidate, "load ", 5) == 0;
		if (loads != (strcmp(prefix, "load ") == 0)) continue;
		strcpy(line, candidate + (loads ? 5 : 0));
		if (seen++ == index) break;
	}
	fclose(f);
	return seen > 0;
}

static void unescape_line_breaks(char *text) {
	char *to = text;
	for (char *from = text; *from != 0; from++) {
		if (from[0] == '\\' && (from[1] == 'n' || from[1] == 'r')) {
			*to++ = *++from == 'n' ? '\n' : '\r';
		} else {
			*to++ = *from;
		}
	}
	*to = 0;
}

const void *SherpaOnnxCreateOfflineRecognizer(const void *config) {
	char line[LINE_BYTES];
	if (next_answer("load ", 0, line)) {
		if (strcmp(line, "refuse") == 0) return NULL;
		usleep((useconds_t)atoi(line) * 1000);
	}
	return config;
}

const struct stream *SherpaOnnxCreateOfflineStream(const void *recognizer) {
	(void)recognizer;
	return calloc(1, sizeof(struct stream));
}

void SherpaOnnxDestroyOfflineStream(struct stream *stream) { free(stream); }

void SherpaOnnxAcceptWaveformOffline(struct stream *stream, int32_t rate, const float *samples, int32_t count) {
	float loudest = 0;
	(void)stream;
	for (int32_t i = 0; i < count; i++) {
		if (samples[i] > loudest) loudest = samples[i];
	}
	if (rate != 16000 || loudest > 1) abort();
	append(STARTED, count);
}

void SherpaOnnxDecodeOfflineStream(const void *recognizer, struct stream *stream) {
	char line[LINE_BYTES];
	int delay_ms = 0;
	char outcome[16] = "say";
	int text_at = 0;
	(void)recognizer;
	if (!next_answer("", count_lines(STARTED) - 1, line)) strcpy(line, "0 say Hello from the stand-in engine.");
	sscanf(line, "%d %15s %n", &delay_ms, outcome, &text_at);
	usleep((useconds_t)delay_ms * 1000);
	if (strcmp(outcome, "crash") == 0) {
		fprintf(stderr, "%s\n", line + text_at);
		_exit(134);
	}
	stream->has_no_result = strcmp(outcome, "nothing") == 0;
	if (strcmp(outcome, "say") == 0) strcpy(stream->text, line + text_at);
	unescape_line_breaks(stream->text);
	append(FINISHED, 1);
}

const struct result *SherpaOnnxGetOfflineStreamResult(const struct stream *stream) {
	struct result *result;
	if (stream->has_no_result) return NULL;
	result = malloc(sizeof *result);
	result->text = stream->text;
	return result;
}

void SherpaOnnxDestroyOfflineRecognizerResult(struct result *result) { free(result); }
