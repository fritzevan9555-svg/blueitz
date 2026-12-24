#include <stdlib.h>
extern void BZDisconnect(void);
extern void BZSetVisible(int visible);
extern int BZConnect(int port, const char* token);
extern void BZRelease(void* p, size_t n);
extern void* BZRead(int* w, int* h, int* r);
extern int BZStatus(void);
extern int BZTouch(int x, int y, int pressed, int secondX, int secondY);
extern int BZKey(const char* name, int kind);
extern int BZRotate(int angle);
extern int BZSetClip(const char* text);
extern char* BZGetClip(void);
extern int BZShutdown(void);
