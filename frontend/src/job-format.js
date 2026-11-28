export function formatSalary(job,locale=undefined){
 const min=job.salary_min,max=job.salary_max;
 if(min==null&&max==null)return 'Salary not provided';
 if(!job.salary_currency||!job.salary_period)return 'Salary details incomplete';
 let format;try{format=new Intl.NumberFormat(locale,{style:'currency',currency:job.salary_currency,maximumFractionDigits:0})}catch{return 'Salary details unavailable'}
 const range=min!=null&&max!=null?(min===max?format.format(min):`${format.format(min)} – ${format.format(max)}`):min!=null?`From ${format.format(min)}`:`Up to ${format.format(max)}`;
 return `${range} per ${job.salary_period}`;
}
