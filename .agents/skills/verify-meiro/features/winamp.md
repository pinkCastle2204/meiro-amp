# Winamp Classic mode

## Entry points

- Settings → **Winamp Classic** card (`Winamp Classic mode` switch, `Separate` / `Unified` window layout, `1.00×`–`2.00×` fractional UI scale slider & `0.05×` steppers, `Spectrum` / `Waveform` / `VU Meter` / `Off` audio visualizer selector, Playlist/Equalizer toggles, `.wsz` picker, local skin browser, `Restore default skin`).
- Command palette (`Ctrl+K`) → `Switch to Winamp Classic mode` / `Switch to normal Meiro UI`.
- Winamp main player window (`275x116`, double-size / fractional scale, windowshade `275x14`, clickable visualizer box & right-click context menu), equalizer (`275x116`), and playlist editor (resizable in `25x29` tile increments), either floating separately or stacked cleanly in unified window mode.

## Headless verification

- Safe `.wsz` reader, BMP decoding, sprite hit testing, config/region parsing, resource/FD leak checks, and FFT/Waveform/VU DSP analyzer in `winamp/`.
- Non-allocating stereo PCM tap ring buffer and pause/stop clearing in `player/`.
- Main UI isolation (`WinampMode == false` leaves `a.winamp.skin == nil`), playback/queue/EQ synchronization, fractional scaling (`0.05×` clamping & rendered pixel dimensions), unified single-window composition, live PCM audio-reactive visualizer modes & decay on pause, Playlist/EQ close without stopping audio, atomic failed skin switch preserving old skin, and repeated skin-switch memory checks in `winamp_mode_test.go`.

## Native-only items

- Separate OS frameless toplevel windows vs single unified window transitions, window dragging (`DragWindow`), non-rectangular `SetInputRegion` click-through masks, and `.wsz` drag-and-drop across Linux Wayland/X11 and Windows.
- Hardware Vulkan vs GTK4 pixel release/restore behavior under real compositor surfaces.
