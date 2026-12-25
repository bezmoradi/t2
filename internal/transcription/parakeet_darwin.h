#include <stdbool.h>
#include <stdint.h>

bool t2_neural_engine_supported(void);
void *t2_parakeet_load(const char *folder, char **error);
int t2_parakeet_transcribe(void *parakeet, const float *samples, int count,
                           int32_t *tokens, int capacity, char **error);
