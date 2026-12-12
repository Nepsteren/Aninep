import {useEffect,useRef,useState} from 'react';
import Hls from 'hls.js';
import {api,Variant} from './api';

type GPUFeatureLike = { requestAdapter: () => Promise<any> };

async function startAnime4K(video:HTMLVideoElement,canvas:HTMLCanvasElement):Promise<()=>void> {
 const gpu=(navigator as Navigator & {gpu?:GPUFeatureLike}).gpu;
 if(!gpu)throw new Error('WebGPU unavailable');
 const adapter=await gpu.requestAdapter();if(!adapter)throw new Error('WebGPU adapter unavailable');
 const device=await adapter.requestDevice();
 const width=Math.max(video.videoWidth,1),height=Math.max(video.videoHeight,1);
 const input=device.createTexture({size:{width,height},format:'rgba8unorm',usage:0x04|0x02});
 let anime:any;
 try {
  const {CNNx2UL}=await import('anime4k-webgpu');
  anime=new CNNx2UL({device,inputTexture:input});
  const output=anime.getOutputTexture();
  canvas.width=width*2;canvas.height=height*2;
  const context=(canvas as any).getContext('webgpu') as any;if(!context)throw new Error('WebGPU canvas context unavailable');
  const format=(navigator as Navigator & {gpu:any}).gpu.getPreferredCanvasFormat();
  context.configure({device,format,alphaMode:'opaque'});
  const module=device.createShaderModule({code:`@group(0) @binding(0) var frameTex: texture_2d<f32>;
@group(0) @binding(1) var frameSampler: sampler;
struct VertexOut { @builtin(position) position: vec4f, @location(0) uv: vec2f };
@vertex fn vs(@builtin(vertex_index) i:u32)->VertexOut { var p=array<vec2f,3>(vec2f(-1.0,-1.0),vec2f(3.0,-1.0),vec2f(-1.0,3.0));var o:VertexOut;o.position=vec4f(p[i],0.0,1.0);o.uv=p[i]*vec2f(0.5,-0.5)+vec2f(0.5,0.5);return o;}
@fragment fn fs(i:VertexOut)->@location(0) vec4f { return textureSample(frameTex,frameSampler,i.uv); }`});
  const renderPipeline=device.createRenderPipeline({layout:'auto',vertex:{module,entryPoint:'vs'},fragment:{module,entryPoint:'fs',targets:[{format}]},primitive:{topology:'triangle-list'}});
  const sampler=device.createSampler({magFilter:'linear',minFilter:'linear'});
  const bindGroup=device.createBindGroup({layout:renderPipeline.getBindGroupLayout(0),entries:[{binding:0,resource:output.createView()},{binding:1,resource:sampler}]});
  let raf=0,alive=true;
  const frame=()=>{if(!alive)return;if(video.readyState>=2&&video.videoWidth>0){device.queue.copyExternalImageToTexture({source:video},{texture:input},{width,height});const encoder=device.createCommandEncoder();anime.pass(encoder);const pass=encoder.beginRenderPass({colorAttachments:[{view:context.getCurrentTexture().createView(),clearValue:{r:0,g:0,b:0,a:1},loadOp:'clear',storeOp:'store'}]});pass.setPipeline(renderPipeline);pass.setBindGroup(0,bindGroup);pass.draw(3);pass.end();device.queue.submit([encoder.finish()]);}raf=requestAnimationFrame(frame);};
  frame();
  return ()=>{alive=false;cancelAnimationFrame(raf);context.unconfigure?.();output.destroy?.();input.destroy?.();device.destroy?.();canvas.width=0;canvas.height=0;};
 } catch(err) { anime?.getOutputTexture?.().destroy?.();input.destroy?.();device.destroy?.();throw err; }
}

function startWebGL(video:HTMLVideoElement,canvas:HTMLCanvasElement):()=>void {
 const gl=canvas.getContext('webgl2',{alpha:false,antialias:true});
 if(!gl) throw new Error('WebGL2 unavailable');
 const vertex=`#version 300 es\nin vec2 p;out vec2 uv;void main(){uv=p*.5+.5;gl_Position=vec4(p,0.,1.);}`;
 const fragment=`#version 300 es\nprecision highp float;in vec2 uv;out vec4 color;uniform sampler2D frame;uniform vec2 texel;void main(){vec3 c=texture(frame,uv).rgb;vec3 n=texture(frame,uv+vec2(0.,texel.y)).rgb;vec3 s=texture(frame,uv-vec2(0.,texel.y)).rgb;vec3 e=texture(frame,uv+vec2(texel.x,0.)).rgb;vec3 w=texture(frame,uv-vec2(texel.x,0.)).rgb;color=vec4(clamp(c*1.65-(n+s+e+w)*.1625,0.,1.),1.);}`;
 const compile=(type:number,source:string)=>{const sh=gl.createShader(type);if(!sh)throw new Error('shader allocation failed');gl.shaderSource(sh,source);gl.compileShader(sh);if(!gl.getShaderParameter(sh,gl.COMPILE_STATUS))throw new Error(gl.getShaderInfoLog(sh)||'shader compile failed');return sh;};
 const program=gl.createProgram();if(!program)throw new Error('program allocation failed');const vertexShader=compile(gl.VERTEX_SHADER,vertex),fragmentShader=compile(gl.FRAGMENT_SHADER,fragment);gl.attachShader(program,vertexShader);gl.attachShader(program,fragmentShader);gl.linkProgram(program);gl.deleteShader(vertexShader);gl.deleteShader(fragmentShader);if(!gl.getProgramParameter(program,gl.LINK_STATUS))throw new Error(gl.getProgramInfoLog(program)||'shader link failed');
 const buffer=gl.createBuffer();const texture=gl.createTexture();if(!buffer||!texture)throw new Error('WebGL resource allocation failed');
 gl.bindBuffer(gl.ARRAY_BUFFER,buffer);gl.bufferData(gl.ARRAY_BUFFER,new Float32Array([-1,-1,1,-1,-1,1,1,1]),gl.STATIC_DRAW);
 gl.useProgram(program);const loc=gl.getAttribLocation(program,'p');gl.enableVertexAttribArray(loc);gl.vertexAttribPointer(loc,2,gl.FLOAT,false,0,0);
 gl.activeTexture(gl.TEXTURE0);gl.bindTexture(gl.TEXTURE_2D,texture);gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_MIN_FILTER,gl.LINEAR);gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_MAG_FILTER,gl.LINEAR);gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_WRAP_S,gl.CLAMP_TO_EDGE);gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_WRAP_T,gl.CLAMP_TO_EDGE);
 gl.uniform1i(gl.getUniformLocation(program,'frame'),0);gl.uniform2f(gl.getUniformLocation(program,'texel'),1/Math.max(video.videoWidth,1),1/Math.max(video.videoHeight,1));
 let raf=0;let alive=true;
 const frame=()=>{if(!alive)return;if(video.readyState>=2&&video.videoWidth>0){const w=video.videoWidth*2,h=video.videoHeight*2;if(canvas.width!==w||canvas.height!==h){canvas.width=w;canvas.height=h;gl.viewport(0,0,w,h);}gl.bindTexture(gl.TEXTURE_2D,texture);gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL,1);gl.texImage2D(gl.TEXTURE_2D,0,gl.RGBA,gl.RGBA,gl.UNSIGNED_BYTE,video);gl.drawArrays(gl.TRIANGLE_STRIP,0,4);}raf=requestAnimationFrame(frame);};
 frame();
 return ()=>{alive=false;cancelAnimationFrame(raf);gl.deleteTexture(texture);gl.deleteBuffer(buffer);gl.deleteProgram(program);canvas.width=0;canvas.height=0;};
}

export default function Player({variant,premium,episodeId}:{variant:Variant;premium:boolean;episodeId:number}){
 const video=useRef<HTMLVideoElement>(null);const gpuCanvas=useRef<HTMLCanvasElement>(null);const glCanvas=useRef<HTMLCanvasElement>(null);
 const [adDone,setAdDone]=useState(premium);const [skip,setSkip]=useState(false);const [upscale,setUpscale]=useState(false);const [engine,setEngine]=useState('');const [upscaleError,setUpscaleError]=useState('');
 useEffect(()=>{if(premium){setAdDone(true);return;}setAdDone(false);const t=window.setTimeout(()=>setAdDone(true),5000);return()=>clearTimeout(t)},[premium,variant.variant_id]);
 useEffect(()=>{if(!adDone||!video.current)return;const el=video.current;let h:Hls|undefined;
  if(Hls.isSupported()){h=new Hls();h.loadSource(variant.hls_manifest_url);h.attachMedia(el)}else if(el.canPlayType('application/vnd.apple.mpegurl'))el.src=variant.hls_manifest_url;
  const save=()=>{if(el.currentTime>0)void api('/progress',{method:'PUT',body:JSON.stringify({episode_id:episodeId,variant_id:variant.variant_id,position_sec:el.currentTime})}).catch(()=>{});};
  void api<{position_sec:number}>(`/progress/${episodeId}`).then(p=>{if(video.current===el&&p.position_sec>0)el.currentTime=p.position_sec}).catch(()=>{});
  const interval=window.setInterval(save,5000);el.addEventListener('pause',save);
  return()=>{window.clearInterval(interval);el.removeEventListener('pause',save);h?.destroy();save();};
 },[adDone,variant,episodeId]);
 useEffect(()=>{
  const el=video.current, gpuTarget=gpuCanvas.current, glTarget=glCanvas.current;
  setEngine('');setUpscaleError('');
  if(!upscale||!premium||!el||!gpuTarget||!glTarget)return;
  let cleanup=()=>{};let cancelled=false;
  const start=async()=>{
   const gpu=(navigator as Navigator & {gpu?:GPUFeatureLike}).gpu;
   if(gpu){
    try{cleanup=await startAnime4K(el,gpuTarget);if(cancelled){cleanup();return;}setEngine('WebGPU · Anime4K CNN x2');return;}
    catch(err){if(cancelled)return;setUpscaleError('Anime4K WebGPU не запустился — включён резервный WebGL2.');}
   }
   if(cancelled)return;
   try{cleanup=startWebGL(el,glTarget);setEngine('WebGL2 · sharpening / 2× render');}
   catch(err){setUpscaleError(err instanceof Error?err.message:'Не удалось запустить апскейл.');setUpscale(false);}
  };
  void start();
  return()=>{cancelled=true;cleanup();gpuTarget.width=0;gpuTarget.height=0;glTarget.width=0;glTarget.height=0;};
 },[upscale,premium,variant.variant_id]);
 const check=()=>{const current=video.current?.currentTime??0;setSkip(current>=variant.intro_start_sec&&current<=variant.intro_end_sec);};
 return <section className="player">
  {!adDone?<div className="ad">Рекламная заглушка · 5 секунд</div>:<><div className={`video-stage ${upscale?'upscaled':''}`}><video ref={video} controls playsInline onTimeUpdate={check}/>{upscale&&<><canvas ref={gpuCanvas} className="upscale-canvas" style={{display:engine.startsWith('WebGPU')?'block':'none'}} aria-label="Anime4K WebGPU"/><canvas ref={glCanvas} className="upscale-canvas" style={{display:engine.startsWith('WebGL2')?'block':'none'}} aria-label="WebGL2 sharpened video"/></>}</div>{skip&&<button className="skip" onClick={()=>{if(video.current)video.current.currentTime=variant.intro_end_sec;setSkip(false)}}>Пропустить опенинг</button>}</>}
  {premium&&adDone&&<label className="upscale"><input type="checkbox" checked={upscale} onChange={e=>setUpscale(e.target.checked)}/> Апскейл видео</label>}
  {engine&&<small className="gpu-badge">{engine}</small>}{upscaleError&&<small className="gpu-error">{upscaleError}</small>}
 </section>;
}
