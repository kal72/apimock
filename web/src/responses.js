import { defaultFlow, headersFromRows } from './flow.js';

export const MAX_MOCK_FILE_BYTES = 10 * 1024 * 1024;

export function responseConfig(form){
 const mode = form.response_mode || 'static';
 if(!['static','dynamic','file'].includes(mode))throw Error('Choose Static JSON, Dynamic JSON, or File download.');
 if(mode === 'file'){
  if(!form.file_id)throw Error('Upload or select a file for a File download response.');
  const disposition = form.file_disposition === 'inline' ? 'inline' : 'attachment';
  return {
   status:form.status,
   body:'',
   headers:headersFromRows(form.headers),
   delay_ms:form.delay_ms,
   response_mode:'file',
   response_seed:'',
   file_id:form.file_id,
   file_name:(form.file_name || '').trim() || 'download',
   file_content_type:(form.file_content_type || '').trim() || 'application/octet-stream',
   file_size:Number(form.file_size || 0),
   file_disposition:disposition
  };
 }
 if(form.body)JSON.parse(form.body);
 return {status:form.status,body:form.body,headers:headersFromRows(form.headers),delay_ms:form.delay_ms,response_mode:mode,response_seed:form.response_seed || ''};
}
export const responseEditor={
 variablePicker:null,
 responseVariable:{source:'request.body',field:'name',target:'body',key:'value',hasDefault:false,defaultJSON:'"Guest"',arguments:'[1, 100]'},
 openResponseVariables(section){this.variablePicker=this.variablePicker===section?null:section;},
 async uploadResponseFile(section, event){
  const input = event?.target;
  const file = input?.files?.[0];
  if(!file || !this.workspace?.id)return;
  const form = this.scenarioForm[section];
  if(file.size <= 0){this.dialogError='Uploaded file must not be empty.';if(input)input.value='';return;}
  if(file.size > MAX_MOCK_FILE_BYTES){this.dialogError='File size must not exceed 10 MiB.';if(input)input.value='';return;}
  form.fileUploading = true;
  this.dialogError = '';
  try{
   const body = new FormData();
   body.append('file', file);
   const res = await fetch(`/api/workspaces/${this.workspace.id}/files`, {
    method:'POST',
    headers:this.csrfToken ? {'X-CSRF-Token':this.csrfToken} : {},
    body
   });
   if(res.status === 401){window.location.assign('/login');throw Error('Your session has expired. Sign in again.');}
   const result = await res.json();
   if(!res.ok)throw Error(result.error || 'File upload failed');
   form.file_id = result.id;
   form.file_name = result.filename;
   form.file_content_type = result.content_type;
   form.file_size = result.size_bytes;
   if(!form.file_disposition)form.file_disposition = 'attachment';
   if(Array.isArray(this.workspaceFiles)){
    this.workspaceFiles = [result, ...this.workspaceFiles.filter(item => item.id !== result.id)];
   }
   this.notify?.(`Uploaded "${result.filename}".`);
  }catch(error){
   this.dialogError = error.message;
  }finally{
   form.fileUploading = false;
   if(input)input.value = '';
  }
 },
 selectExistingFile(section, fileID){
  const form = this.scenarioForm[section];
  if(!fileID){this.clearResponseFile(section);return;}
  const found = (this.workspaceFiles || []).find(item => item.id === fileID);
  if(!found)return;
  form.file_id = found.id;
  form.file_name = found.filename;
  form.file_content_type = found.content_type;
  form.file_size = found.size_bytes;
  if(!form.file_disposition)form.file_disposition = 'attachment';
  this.dialogError = '';
 },
 clearResponseFile(section){
  const form = this.scenarioForm[section];
  form.file_id = '';
  form.file_name = '';
  form.file_content_type = '';
  form.file_size = 0;
  form.file_disposition = 'attachment';
 },
 insertResponseVariable(section){
  try{
   const v=this.responseVariable,form=this.scenarioForm[section];let source=v.source;
   if(source==='environment'){
    if(!/^[A-Za-z_][A-Za-z0-9_]{0,63}$/.test(v.field))throw Error('Select an environment variable.');source+='.'+v.field;
   } else if(['request.path','request.query','request.headers','request.body','request.form'].includes(source)){
    if(!/^[A-Za-z0-9_.$-]+$/.test(v.field))throw Error('Enter a field path using letters, numbers, dots, underscores or hyphens.');source+='.'+v.field;
   }
   if(['generate.integer','generate.choice'].includes(source))source+=': '+JSON.stringify(JSON.parse(v.arguments));
   if(v.hasDefault && v.source.startsWith('request.'))source+=' | default: '+JSON.stringify(JSON.parse(v.defaultJSON));
   const expression='{{ '+source+' }}';
   if(!v.key.trim())throw Error('Enter the response field or header name.');
   if(v.target==='headers'){
    const existing=form.headers.find(h=>h.key.toLowerCase()===v.key.trim().toLowerCase());
    if(existing)existing.value=expression;else form.headers.push({key:v.key.trim(),value:expression});
   }else{
    const body=JSON.parse(form.body || '{}');if(!body || Array.isArray(body)||typeof body!=='object')throw Error('Insert variable requires an object body. Edit array/scalar templates directly in the JSON editor.');
    if(Object.hasOwn(body,v.key) && !window.confirm(`Replace response field "${v.key}"?`))return;
    Object.defineProperty(body,v.key,{value:expression,enumerable:true,configurable:true,writable:true});form.body=JSON.stringify(body,null,2);
   }
   this.dialogError='';this.variablePicker=null;
  }catch(error){this.dialogError=error.message;}
 },
 async previewResponse(section){
  const form=this.scenarioForm[section];form.previewBusy=true;form.previewError='';form.previewResult=null;
  try{
   const flow=defaultFlow();flow.nodes.find(n=>n.type==='response').config=responseConfig(form);
   form.previewResult=await this.request('/api/test','POST',{...JSON.parse(this.testInput),environment_id:this.activeEnvironmentID,flow,method:this.endpoint.method,path:this.endpoint.path});
  }catch(error){form.previewError=error.message;}finally{form.previewBusy=false;}
 }
};
