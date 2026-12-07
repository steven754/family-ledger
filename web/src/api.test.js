import { it, expect, vi, afterEach } from 'vitest'
import { api, setToken } from './api'
afterEach(()=>{vi.unstubAllGlobals();setToken('')})
it('shares one refresh for simultaneous 401s and reuses the new access token',async()=>{
 setToken('old');let refreshes=0;let release;const gate=new Promise(r=>release=r)
 vi.stubGlobal('fetch',vi.fn(async(url,options)=>{if(url==='/api/auth/refresh'){refreshes++;await gate;return new Response(JSON.stringify({code:'OK',data:{access_token:'new'}}))};if(options.headers.Authorization==='Bearer old')return new Response(JSON.stringify({code:'UNAUTHORIZED'}),{status:401});return new Response(JSON.stringify({code:'OK',data:'ok'}))}))
 const requests=Array.from({length:8},()=>api('/ledgers'));await new Promise(r=>setTimeout(r,20));expect(refreshes).toBe(1);release();expect(await Promise.all(requests)).toEqual(Array(8).fill('ok'));expect(refreshes).toBe(1)
})
