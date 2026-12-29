#!/usr/bin/python3
from Xlib import X, display

desk = display.Display()
modifiers = [list(keycodes) for keycodes in desk.get_modifier_mapping()]
modifiers[X.ControlMapIndex] = [0] * len(modifiers[X.ControlMapIndex])
desk.set_modifier_mapping(modifiers)
desk.sync()
print(sum(1 for keycode in desk.get_modifier_mapping()[X.ControlMapIndex] if keycode))
