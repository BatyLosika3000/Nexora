#include "../remote/frame_geometry.h"
#include <cassert>
#include <array>
#include <iostream>
int main() {
 nxframe::Crop c{};
 assert(nxframe::crop(1016,838,{-1000,-170,0,630},{-1008,-200,8,638},c));
 assert(c.x==8&&c.y==30&&c.w==1000&&c.h==800&&c.ow==900&&c.oh==720);
 assert(!nxframe::crop(1015,838,{-1000,-170,0,630},{-1008,-200,8,638},c));
 assert(!nxframe::crop(1000,800,{0,0,1001,800},{0,0,1000,800},c));
 assert(nxframe::crop(600,1800,{0,0,600,1800},{0,0,600,1800},c)&&c.ow==320&&c.oh==960);
 assert(!nxframe::safeSize(8192,8192)&&!nxframe::safeSize(0,200));
 c={0,0,4,2,3,2};
 std::array<unsigned char,40> pitched{};std::array<unsigned char,24> o{};
 pitched[4]=100;pitched[8]=200;pitched[12]=240;pitched[20]=37;pitched[32]=78;
 assert(nxframe::resize(pitched.data(),20,c,o.data(),o.size()));
 assert(o[0]==0&&o[4]==150&&o[8]==240&&o[12]==37&&o[20]==78);
 for(int i=3;i<24;i+=4)assert(o[i]==255);
 assert(!nxframe::resize(pitched.data(),15,c,o.data(),o.size()));
 assert(!nxframe::resize(pitched.data(),20,c,o.data(),23));
 std::cout<<"client crop, negative origin, resize, row pitch, limits: PASS\n";
}
