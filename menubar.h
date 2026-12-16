// Menu bar (status item) for XREAL One Deck. Implemented in menubar.m.
#ifndef XD_MENUBAR_H
#define XD_MENUBAR_H

// Actions sent back to Go through goMenuAction(action, index).
enum { XD_OPEN = 1, XD_PROFILE = 2, XD_UPDATE = 3, XD_LOGIN = 4, XD_QUIT = 5 };

void menubarRun(void);                                // blocks; call on the main thread
void menubarSetStatus(const char *text);              // first, greyed-out line
void menubarSetProfiles(const char *names, int autoIdx); // names joined by newline; autoIdx = index or -1
void menubarSetUpdate(const char *label, int install);// label for the update item
void menubarSetLogin(int on, int enabled);            // checkmark on "Launch at login"
void menubarQuit(void);

// Control panel window (panel.m).
void panelShow(const char *url);   // open or bring forward, loading url
int panelVisible(void);
void panelInstallMainMenu(void);

#endif
