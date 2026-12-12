import {useEffect,useRef,useState} from 'react';import Hls from 'hls.js';import {api,Variant} from './api';
export default function Player({variant,premium,episodeId}:{variant:Variant;premium:boolean;episodeId:number}){
 const video=useRef<HTMLVideoElement>(null);const [adDone,setAdDone]=useState(premium);const [skip,setSkip]=useState(false);const [upscale,setUpscale]=useState(false);
 useEffect(()=>{if(premium){setAdDone(true);return;}setAdDone(false);const t=window.setTimeout(()=>setAdDone(true),5000);return()=>clearTimeout(t)},[premium,variant.variant_id]);
 useEffect(()=>{if(!adDone||!video.current)return;const el=video.current;let h:Hls|undefined;
 if(Hls.isSupported()){h=new Hls();h.loadSource(variant.hls_manifest_url);h.attachMedia(el)}else if(el.canPlayType('application/vnd.apple.mpegurl'))el.src=variant.hls_manifest_url;
 const save=()=>{if(el.currentTime>0)void api('/progress',{method:'PUT',body:JSON.stringify({episode_id:episodeId,variant_id:variant.variant_id,position_sec:el.currentTime})}).catch(()=>{})};
 void api<{position_sec:number}>(`/progress/${episodeId}`).then(p=>{if(p.position_sec>0)el.currentTime=p.position_sec}).catch(()=>{});
 const interval=window.setInterval(save,5000);el.addEventListener('pause',save);return()=>{clearInterval(interval);el.removeEventListener('pause',save);h?.destroy();save()};
 },[adDone,variant,episodeId]);
 const check=()=>setSkip((video.current?.currentTime ?? 0)>=variant.intro_start_sec&&(video.current?.currentTime ?? 0)<=variant.intro_end_sec);
 return <section className="player">{!adDone?<div className="ad">Рекламная заглушка · {5} секунд</div>:<><video ref={video} controls playsInline onTimeUpdate={check}/>{skip&&<button className="skip" onClick={()=>{if(video.current)video.current.currentTime=variant.intro_end_sec;setSkip(false)}}>Пропустить опенинг</button>}</>}
 {premium&&<label className="upscale"><input type="checkbox" checked={upscale} onChange={e=>setUpscale(e.target.checked)}/> Клиентский апскейл (демо)</label>}
 </section>
}
