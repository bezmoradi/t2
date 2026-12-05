import gi

gi.require_version("Gtk", "3.0")
from gi.repository import Gtk

window = Gtk.Window(title="desk-entry")
window.add(Gtk.Entry())
window.connect("destroy", Gtk.main_quit)
window.show_all()
window.present()
Gtk.main()
