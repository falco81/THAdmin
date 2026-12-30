// The browser build plays no MIDI music (sounds and speech work).
#include "fluid_player.h"
#include <stdexcept>
fluid_player::fluid_player(const std::string&) { throw std::runtime_error("no MIDI in the browser"); }
fluid_player::~fluid_player() = default;
void fluid_player::set_volume(double) {}
void fluid_player::play_xmi(const unsigned char*, size_t) {}
void fluid_player::stop() {}
void fluid_player::pause() {}
void fluid_player::resume() {}
