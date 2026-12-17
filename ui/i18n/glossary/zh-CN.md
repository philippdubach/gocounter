# Glossary: Simplified Chinese (zh-CN)

## Form of address

你, not 您. The English talks to the reader plainly, and Chinese developer tools (GitHub, VS Code, Plausible) use 你. 您 would sound like a bank or a support desk. Most messages need no pronoun at all; leave it out where Chinese allows.

## Core terms

| English | zh-CN | Note |
|---|---|---|
| visitor | 访客 | After a number: 位访客 (`# 位访客`) |
| view (page view) | 浏览量 (metric, column) / 次浏览 (after a number) | Not 访问量, which means visits |
| visit | 访问 | |
| page | 页面 | |
| source | 来源 | "Direct or unknown": 直接访问或未知 |
| channel | 渠道 | |
| referring page | 引荐页面 | |
| campaign | 推广活动 | Not 广告系列 (Google Ads term) |
| entry page | 入口页面 | As in 百度统计 |
| event | 事件 | After a number: 个事件 |
| goal | 目标 | reach a goal: 达成目标 |
| note | 备注 | |
| reading time | 阅读时长 | |
| Finished | 读完率 (metric, column) / 读完 (after a value) | |
| One page only | 只看一页 | Deliberately not 跳出率, as the English avoids "bounce rate" |
| period | 时间段 | |
| Last 30 days | 过去 30 天 | Same word in menu and sentence |
| filter | 筛选 (verb) / 筛选条件 (noun) | Clear filters: 清除筛选 |
| dashboard | 仪表盘 | |
| settings | 设置 | |
| sign in / sign out | 登录 / 退出登录 | |
| passkey | 通行密钥 | Apple's and Google's Chinese term |
| authenticator app | 身份验证器应用 | |
| authenticator code | 验证码 | |
| recovery code | 恢复码 | |
| public site | 公开站点 | |
| site | 站点 | |
| export | 导出 | Export CSV: 导出 CSV |
| colour theme | 配色 | Theme names translated (莓果, 经典, 蕨绿…) |
| appearance / light / dark / same as system | 外观 / 浅色 / 深色 / 跟随系统 | |
| country | 国家/地区 | Standard in mainland products |
| region (within a country) | 区域 | Not 地区, to keep it apart from 国家/地区 |
| operating system | 操作系统 | |
| search terms | 搜索词 | |
| page speed | 页面速度 | |
| busiest times | 高峰时段 | |
| custom fields | 自定义字段 | |
| change (column) | 变化 | |
| share (column) | 占比 | |

## Punctuation and numbers

- Full-width punctuation in Chinese text: ，。：；？！“”（）. Use the single ellipsis "…" everywhere, as in the English source (保存中…).
- One space between Chinese and Latin letters or digits: "导出 CSV", "过去 30 天", "Google 只能…". Treat number-like values ({visitors}, {views}, {day}, {host}, {page}) as Latin: "按 {value} 筛选". No space next to full-width punctuation, and none next to values that are themselves Chinese phrases ({period}, {before}, {metric}, {unit}).
- Measure words after numbers: 位 for visitors and readers, 次 for views and times shown, 个 for events, codes and other things.
- Plurals: Chinese has only `other`; keep the `{n, plural, other {…}}` structure. `=1` or `=0` forms are fine where a word reads better than a digit (前一天).
- Numbers, dates and percentages come from Intl (zh-CN). Write digits only where the English does; spell out small counts the English spells out (六位数字, 十次, 两到三天).
- Summary sentences put the period first: "{period}共有 <strong>… 位访客</strong>，比{before}多 {change}。" The fragments stats.phrase.* and stats.before.* are bare noun phrases (过去 30 天, 今天, 前 30 天, 昨天同一时段) so they work at the start of a sentence and after 比/与.

## Words to avoid

- 您 (see above); 亲, exclamation marks, marketing tone.
- 跳出率, 转化, PV/UV: jargon the English avoids on purpose.
- 网页浏览次数, 访问量 for "views"; 用户 for "visitors".
- 地区 alone for "region" (clashes with 国家/地区).
- 登陆 (a common misspelling of 登录).
