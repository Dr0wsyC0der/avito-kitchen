import http from 'k6/http';
import { check, sleep } from 'k6';
import { Trend, Counter } from 'k6/metrics';
import exec from 'k6/execution';

const profile = __ENV.PROFILE || 'smoke';
const defaults = { smoke:[1,6],load:[5,20],stress:[12,20],spike:[15,12],soak:[3,60],concurrent:[8,8],idempotency:[8,8],mixed:[5,15] };
const [defaultVus,defaultSeconds] = defaults[profile];
const vus = Number(__ENV.VUS || defaultVus);
const seconds = Number(__ENV.SECONDS_COUNT || defaultSeconds);
const staged = profile === 'stress' || profile === 'spike';
const baseline = ['smoke','load','mixed','soak'].includes(profile);
const latency = new Trend('create_ms',true);
const conflicts = new Counter('business_errors');
const technical = new Counter('technical_errors');
export const options = {
  ...(staged ? { stages: [
    {duration: (profile==='stress'?'10s':'1s'),target:vus},
    {duration:seconds+'s',target:vus},{duration:'3s',target:0}
  ] } : {vus,duration:seconds+'s'}),
  summaryTrendStats:['med','p(95)','p(99)','avg','max'],
  thresholds: {
    checks:['rate==1'],technical_errors:['count==0'],
    ...(baseline ? {http_req_duration:['p(95)<300','p(99)<750'],http_req_failed:['rate<0.01']} : {})
  }
};
const root='http://api:8080/api/v1';
const venue='10000000-0000-4000-8000-000000000001';
const basket={restaurant_id:venue,items:[{item_id:'30000000-0000-4000-8000-000000000001',price:15000,quantity:1}]};
function request(path,body,headers={},expected=200,tag=path){
  const res=http.request(body?'POST':'GET',root+path,body?JSON.stringify(body):null,{
    headers:{'Content-Type':'application/json',...headers},tags:{name:tag},timeout:'4s'});
  const ok=check(res,{ 'expected response':r=>r.status===expected });
  const business=!ok&&[409,422].includes(res.status);
  conflicts.add(business?1:0);
  technical.add(!ok&&!business?1:0);
  return res;
}
function create(key){
  const response=request('/orders',{...basket,address:'load'}, {'Idempotency-Key':key},201);
  latency.add(response.timings.duration);
  return response.status===201 ? response.json() : null;
}
export function setup(){
  const first=create(__ENV.RUN+'_setup');
  if(!first) throw new Error('checkout unavailable');
  return first;
}
let last;
export default function(first){
  const index=exec.scenario.iterationInTest;
  const n=(index*37)%100;
  if(profile==='idempotency'){
    const repeat=create(__ENV.RUN+'_setup');
    check(repeat,{'same receipt':r=>r&&r.order_id===first.order_id&&r.token===first.token});
  }else if(profile==='concurrent'||(n>=90&&n<95)){
    last=create(__ENV.RUN+'_'+index);
  }else if(n<45)request('/restaurants');
  else if(n<70)request('/restaurants/'+venue+'/menu');
  else if(n<80)request('/search?q='+encodeURIComponent('Чай'));
  else if(n<90)request('/orders/preview',basket);
  else{
    const v=last||first;
    request('/orders/'+v.order_id,null,{'X-Order-Token':v.token},200,'/orders/{id}');
  }
  sleep(profile==='concurrent'?0.35:0.1);
}
export function handleSummary(data){
  const val=k=>data.metrics[k].values;
  const result={profile,vus,seconds,duration:data.state.testRunDurationMs/1000,requests:val('http_reqs'),latency:val('http_req_duration'),failed:val('http_req_failed'),business:val('business_errors').count,errors:val('technical_errors').count,create:val('create_ms'),checks:val('checks')};
  return {stdout:'RESULT '+JSON.stringify(result)+'\n'};
}
