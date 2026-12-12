const API='/api';
export async function api<T>(path:string,init:RequestInit={}):Promise<T>{const r=await fetch(API+path,{credentials:'include',headers:{'Content-Type':'application/json',...(init.headers||{})},...init});if(!r.ok)throw new Error((await r.text())||r.statusText);return r.json() as Promise<T>}
export type Title={id:number;slug:string;title:string;description:string;poster_url:string;format:string;status:string;year:number;rating:number;views_count:number};
export type Variant={episode_id:number;number:number;episode_name:string;variant_id:number;kind:'dub'|'sub';hls_manifest_url:string;intro_start_sec:number;intro_end_sec:number;studio:string};
