import test from 'node:test';
import assert from 'node:assert/strict';
import {formatSalary} from '../src/job-format.js';

test('salary formatting distinguishes missing values from zero',()=>{
 assert.equal(formatSalary({},'en-US'),'Salary not provided');
 assert.equal(formatSalary({salary_min:0,salary_max:0,salary_currency:'USD',salary_period:'year'},'en-US'),'$0 per year');
 assert.equal(formatSalary({salary_min:10},'en-US'),'Salary details incomplete');
});
test('salary formatting supports ranges and incomplete bounds',()=>{
 assert.equal(formatSalary({salary_min:50000,salary_max:80000,salary_currency:'USD',salary_period:'year'},'en-US'),'$50,000 – $80,000 per year');
 assert.equal(formatSalary({salary_max:50,salary_currency:'USD',salary_period:'hour'},'en-US'),'Up to $50 per hour');
});
