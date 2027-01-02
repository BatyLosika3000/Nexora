#include "../visual_budget.h"
#include <cassert>
#include <iostream>
using namespace nexora_visual;
int main() {
  int n = 0;
  for (int d = 0; d <= 72; d++) assert(visit(false, d, n, 0, 0, 10) == Visit::node);
  assert(visit(false, 73, n, 0, 0, 10) == Visit::skip_branch);
  assert(visit(false, 1, n, 0, 0, 10) == Visit::node);
  assert(visit(true, 73, n, 0, 0, 10) == Visit::stop);
  n = 0;
  for (int i = 0; i < 3000; i++) assert(visit(false, 1, n, 0, 0, 10) == Visit::node);
  assert(visit(false, 1, n, 0, 0, 10) == Visit::stop);
  n = 220; assert(visit(true, 32, n, 0, 0, 10) == Visit::node);
  n = 4096; assert(visit(true, 1, n, 0, 0, 10) == Visit::stop);
  n = 0;
  assert(visit(false, 1, n, 0, 11, 10) == Visit::stop);
  assert(visit(false, 1, n, 115001, 10, 10) == Visit::stop);
  std::cout << "semantic/strict UIA sibling, depth, time, size, visit limits passed\n";
}
