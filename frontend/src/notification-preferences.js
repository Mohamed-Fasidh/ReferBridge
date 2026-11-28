// Omit an unchanged alert preference so unrelated changes are not blocked
// when alert availability changes between loading and saving the form.
export function alertEmailUpdate(initial,current) {
 return Boolean(initial)===Boolean(current) ? {} : {job_alert_email:String(Boolean(current))};
}
