/* CPU/Win64 calling-convention oracle only. This does not validate Windows SEH,
 * dynamic function tables, Delphi binaries or the production adapter. */
#define _GNU_SOURCE
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/resource.h>
#include <unistd.h>

#if !defined(__linux__) || !defined(__x86_64__)
#error This oracle requires Linux amd64 and a compiler with ms_abi support.
#endif

typedef uint64_t (__attribute__((ms_abi)) *leaf_function)(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
static int read_exact(void *data,size_t size){return fread(data,1,size,stdin)==size;}

int main(void){
 struct rlimit no_core={0,0};if(setrlimit(RLIMIT_CORE,&no_core))return 2;
 unsigned char *memory=mmap(NULL,262144,PROT_READ|PROT_WRITE,MAP_PRIVATE|MAP_ANONYMOUS,-1,0);
 if(memory==MAP_FAILED)return 3;
 printf("%llx\n",(unsigned long long)(uintptr_t)memory);if(fflush(stdout))return 4;
 uint32_t header[6]; /* source/image/helper/pool bytes, pool offset, sample count */
 if(!read_exact(header,sizeof(header)))return 5;
 uint32_t source_size=header[0],image_size=header[1],helper_size=header[2],pool_size=header[3],pool_offset=header[4],samples=header[5];
 if(!source_size||source_size>4096||!image_size||image_size>16384||!helper_size||helper_size>4096||pool_size>131072||!samples||samples>1024)return 6;
 if(pool_offset!=4096&&pool_offset!=65536)return 6;
 if(pool_offset==4096&&pool_size>4096)return 6;
 if(!read_exact(memory,source_size)||!read_exact(memory+8192,image_size)||!read_exact(memory+32768,helper_size))return 7;
 if(mprotect(memory,65536,PROT_READ|PROT_EXEC))return 8;
 size_t pages=pool_size?(pool_size+4095u)&~4095u:4096u;
 if(mprotect(memory+pool_offset,pages,PROT_READ|PROT_WRITE))return 8;
 leaf_function original=(leaf_function)(void *)memory,clone=(leaf_function)(void *)(memory+8192);
 unsigned char initial[131072],original_data[131072];
 for(uint32_t i=0;i<samples;i++){
  uint64_t args[6],result[2];
  if(!read_exact(args,sizeof(args))||!read_exact(initial,pool_size))return 9;
  memcpy(memory+pool_offset,initial,pool_size);
  result[0]=original(args[0],args[1],args[2],args[3],args[4],args[5]);
  memcpy(original_data,memory+pool_offset,pool_size);
  memcpy(memory+pool_offset,initial,pool_size);
  result[1]=clone(args[0],args[1],args[2],args[3],args[4],args[5]);
  if(fwrite(result,1,sizeof(result),stdout)!=sizeof(result)||fwrite(original_data,1,pool_size,stdout)!=pool_size||fwrite(memory+pool_offset,1,pool_size,stdout)!=pool_size||fflush(stdout))return 10;
 }
 return munmap(memory,262144)?11:0;
}
