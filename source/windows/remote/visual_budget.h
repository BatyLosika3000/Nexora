#pragma once
#include <cstddef>
#include <cstdint>

namespace nexora_visual {
enum class Visit { node, skip_branch, stop };
// In semantic mode a deeply nested layout branch must not erase unrelated
// following siblings. In strict pixel mode ANY incomplete tree fails closed.
inline Visit visit(bool strict, int depth, int &visited, std::size_t written,
                   std::uint64_t now, std::uint64_t deadline) {
  if (depth > 72) return strict ? Visit::stop : Visit::skip_branch;
  if (visited++ >= (strict ? 4096 : 3000) || now > deadline || written > 115000)
    return Visit::stop;
  return Visit::node;
}
} // namespace nexora_visual
