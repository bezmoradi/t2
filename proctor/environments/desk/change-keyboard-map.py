#!/usr/bin/python3
import sys

from Xlib import X, display

UNUSED_KEYCODE = 255

desk = display.Display()
unchanged = desk.get_keyboard_mapping(UNUSED_KEYCODE, 1)
announced = 0
for _ in range(int(sys.argv[1])):
    desk.change_keyboard_mapping(UNUSED_KEYCODE, unchanged)
    desk.sync()
    while desk.pending_events():
        announced += desk.next_event().type == X.MappingNotify
print(announced)
