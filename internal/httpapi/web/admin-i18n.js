import {interfaceText} from './interface-locale.js';
// Merchant-authored values are never translated. This dictionary localizes
// static interface labels on the existing administration screens.
const en={
 '后台导航':'Administration','公开产品':'Published products','邮件（可选）':'Email (optional)','未启用（可选）':'Disabled (optional)','授权服务':'Licensing service','配置 Licentivo 或自定义授权服务，并完成商品套餐映射':'Connect a licensing provider and map your products and plans','测试收款':'Sandbox payments','配置支付渠道，并完成一次测试付款和退款':'Connect a provider and verify a sandbox payment and refund','DeepL 多语言':'DeepL translations','连接 DeepL，自动生成其余九种语言':'Connect DeepL to generate the other nine translations','正式收款':'Live payments','验证并保存正式收款凭证和 Webhook':'Verify live credentials and webhooks','正式套餐':'Live plans','购买':'Purchase','等待付款':'Awaiting payment','付款失败':'Payment failed','待开通':'Pending activation','待生效':'Scheduled','已到期':'Expired','已撤销':'Revoked','已暂停':'Suspended','期限待确认':'Dates unavailable','即将到期':'Expiring soon','未记录':'Not recorded','已续费为永久':'Renewed to perpetual',
 '经营概览':'Business overview','销售分析':'Sales analytics','产品':'Products','销售套餐':'Sales plans','订单':'Orders','退款':'Refunds','客户':'Customers','系统设置':'Settings','运营工具':'Operations','上线检查':'Launch checklist','同步任务':'Synchronization','语言与翻译':'Language & translation','操作记录':'Audit log','程序接入':'App integration','AI 快速接入':'AI integration','店铺管理员':'Store administrator','运营人员':'Operations','客服人员':'Support','账号中心':'Account','查看商店':'View storefront','退出登录':'Sign out','管理页面':'Admin page','账号菜单':'Account menu','账号操作':'Account actions',
 '注册客户':'Registered customers','正式订单':'Live orders','待发送邮件':'Queued emails','需处理邮件':'Emails needing attention','管理员 · 完整权限':'Administrator · Full access','管理产品与套餐':'Manage products & plans','管理产品':'Manage products','管理套餐':'Manage plans','运行上线检查':'Run checks','每个软件产品拥有自己的介绍、下载页和销售套餐；客户会在首页选择对应产品。':'Each product has its own description, downloads, and plans. Customers choose a product from your storefront.','此处显示配置概览；请进入独立页面执行真实连接与运行状态检测。':'Configuration summary. Run the launch checklist to verify live connections and runtime status.',
 '品牌与产品':'Brand & products','先管理软件产品；品牌资料可在下方按需展开修改。':'Manage your software products. Expand the brand settings below to update your store identity.','添加软件产品':'Add product','软件产品':'Software products','每个产品有独立的介绍、平台安装包、下载页和销售套餐。':'Each product has its own overview, platform installers, download page, and sales plans.','页面简称':'Page slug','平台版本':'Platform versions','状态':'Status','操作':'Actions','编辑':'Edit','查看页面':'View page','首页默认':'Default on homepage','设为首页默认':'Set as homepage default','品牌设置':'Brand settings','按需修改':'Optional','品牌名称、标语和支持邮箱会用于整个网站。':'Your brand name, tagline, and support email are used across the storefront.','品牌名称':'Brand name','简短标语':'Tagline','品牌介绍':'Brand description','支持邮箱':'Support email','保存品牌':'Save brand','草稿':'Draft','已发布':'Published','已下架':'Archived','打开翻译设置':'Translation settings','当前内容原文：':'Source content:','。你只需维护这一种语言；':'Maintain your source language;','保存后 DeepL 会在后台自动更新另外九种译文。':'DeepL updates the other nine translations in the background after saving.','先到“系统设置”连接 DeepL，原文仍会正常保存。':'Connect DeepL in Settings to generate translations. Source content can be saved now.','简体中文':'Simplified Chinese','English':'English',
 '订单管理':'Orders','搜索订单编号、客户邮箱、产品或套餐':'Search order ID, customer email, product, or plan','搜索订单编号、客户邮箱、产品和套餐':'Search order ID, customer email, product, or plan','搜索订单编号、产品或套餐':'Search order ID, product, or plan','全部状态':'All statuses','全部环境':'All environments','正式':'Live','测试':'Sandbox','搜索':'Search','重置':'Reset','待付款':'Pending payment','已关闭':'Closed','已付款':'Paid','退款中':'Refunding','已退款':'Refunded','已撤款':'Reversed','订单编号':'Order ID','客户邮箱':'Customer email','客户 / 产品':'Customer / product','产品 / 套餐':'Product / plan','套餐':'Plan','购买类型':'Purchase type','交易类型':'Transaction type','新购':'Purchase','首次购买':'Purchase','续费':'Renewal','升级':'Upgrade','金额':'Amount','创建时间':'Created','付款时间':'Paid','购买期限':'Purchased term','授权同步':'License sync','同步状态':'Sync status','查看':'View','详情':'Details','上一页':'Previous','下一页':'Next','批量操作':'Bulk actions','清空选择':'Clear selection','关闭订单':'Close order','导出':'Export','处理原因':'Reason','确认':'Confirm','取消':'Cancel','购买环境':'Purchase environment','正式销售':'Live sales','测试预览':'Sandbox preview','待同步':'Pending sync','已同步':'Synchronized','授权未同步':'License sync pending','无需同步':'No sync required','已完成':'Completed','待确认':'Pending','未购买':'No purchases',
 '客户管理':'Customers','查看客户购买的套餐与使用期限。':'View customer purchases, current plans, and coverage periods.','搜索客户邮箱':'Search customer email','搜索全部客户邮箱':'Search all customer emails','账号状态':'Account status','当前套餐':'Current plan','最近付款':'Last payment','下次到期':'Next expiry','正常':'Active','已停用':'Disabled','已关闭账号':'Closed','收起':'Collapse','展开':'Expand','查看套餐期限':'View plan coverage','查看全部购买记录':'View purchase history','产品与套餐':'Products & plans','购买时间':'Purchased','生效时间':'Effective','到期时间':'Expires','套餐状态':'Plan status','有效':'Active','已过期':'Expired','永久':'Permanent','已作废':'Voided','购买记录':'Purchase history','关闭':'Close','注册时间':'Registered','邮箱已验证':'Email verified','邮箱待验证':'Email unverified','无需验证邮箱':'Email verification not required','停用账号':'Disable account','恢复账号':'Enable account','修改角色':'Change role','更多':'More','尚无购买记录':'No purchases yet',
 '创建套餐':'Create plan','刷新授权策略':'Refresh policies','查看测试预览 ↗':'Open sandbox preview ↗','选择 Licentivo 或自定义授权系统，并配置商品映射':'Configure Licentivo or a custom licensing provider and product mappings','每个套餐先选择所属软件产品。':'Select a product for each plan.','产品与授权':'Product & licensing','套餐名称':'Plan name','计费方式':'Pricing','每月':'Monthly','永久授权':'Perpetual','固定期限':'Fixed term','允许新购':'New purchases','允许续费':'Renewals','查看版本':'Version history','发布测试':'Publish to sandbox','发布正式':'Publish live','停止销售':'Stop sales','未发布':'Unpublished','已发布至测试':'Published to sandbox','授权系统':'Licensing','授权连接':'Licensing','映射状态':'Mapping status','价格':'Price','购买期限与总价':'Purchase term & total price','有效版本':'Active version',
 '收款':'Payments','邮件与注册':'Email & registration','网站与安全':'Website & security','条款与政策':'Terms & policies','人员':'Staff','数据':'Data','收款方式':'Payment methods','先完成测试付款和退款，再切换正式收款。':'Verify a sandbox payment and refund before enabling live payments.','测试环境':'Sandbox','正式环境':'Live','测试环境不会产生真实扣款。':'Sandbox transactions do not charge real money.','信用卡与本地支付方式':'Cards & local payment methods','PayPal 账户与银行卡':'PayPal accounts & cards','Waffo Payment API 托管收银台':'Waffo Payment API hosted checkout','Paddle Billing · 软件与数字产品':'Paddle Billing · Software & digital products','未配置':'Not configured','已配置':'Configured','配置':'Configure','连接 Paddle':'Connect Paddle','连接 Stripe':'Connect Stripe','连接 PayPal':'Connect PayPal','连接 Waffo':'Connect Waffo','填写该渠道的测试凭证。':'Enter the sandbox credentials for this provider.','填写该渠道的正式凭证。':'Enter the live credentials for this provider.','验证并保存':'Verify & save','接入文档 ↗':'Integration docs ↗','需要哪些凭证？':'Which credentials do I need?','退款提交后可能等待 Paddle 审核；批准后才会更新为退款完成。':'Paddle may review submitted refunds. They are marked complete only after approval.','验证并保存后，会显示本站专用的 Webhook 回调地址。':'Verify and save to display this store’s webhook URL.','保存':'Save','返回':'Back','必填':'Required',
 '修改软件产品':'Edit product','创建软件产品':'Create product','基本信息':'Basic information','产品介绍':'Product overview','产品文档与政策':'Docs & policies','平台与安装包':'Platforms & installers','发布设置':'Publishing','产品名称':'Product name','产品页面简称':'Page slug','一句话介绍':'Short description','详细介绍':'Description','核心功能（每行一项）':'Key features (one per line)','通用系统要求（可选）':'General requirements (optional)','保存产品':'Save product','搜索优化':'Search optimization','搜索优化设置':'Search optimization','产品版本备注（可选）':'Version note (optional)','展示状态':'Visibility','安装指南':'Installation guide','升级指南':'Upgrade guide','卸载指南':'Uninstall guide','故障排查':'Troubleshooting','服务条款':'Terms of service','隐私政策':'Privacy policy','退款规则':'Refund policy','法律与税务说明':'Legal & tax information','按步骤维护产品资料、独立文档、政策和各平台安装包。':'Manage product content, documentation, policies, and platform installers.','填写客户在产品目录、介绍页和结账流程中看到的名称。':'Set the name shown in the catalog, product page, and checkout.',
 '无期限':'No expiry','暂无记录':'No records','暂无订单':'No orders','暂无客户':'No customers','加载中…':'Loading…','正在加载…':'Loading…'
};
const patterns=[[/^共 (\d+) 位客户$/,'$1 customers'],[/^(\d+) 个产品$/,'$1 products'],[/^第 (\d+) \/ (\d+) 页$/,'Page $1 of $2'],[/^共 (\d+) 条订单$/,'$1 orders'],[/^共 (\d+) 项$/,'$1 items'],[/^还有 (\d+) 个产品$/,'$1 more products'],[/^已有 (\d+) 个产品$/,'$1 more products'],[/^(\d+) \/ (\d+) 就绪$/,'$1 / $2 ready']];
Object.assign(en,{
	'运营工具':'Operations tools','设置分类':'Settings category',
 '到期提醒':'Expiry reminders','有效期到期提醒：':'Expiry reminders:','设置到期提醒':'Configure expiry reminders',
 '在「到期提醒」中启用后，每小时检查一次，按提醒天数通知有邮箱且有明确到期时间的授权，可逐张关闭并选择邮件语言。以最低优先级发送，仅使用扣除注册、找回密码等邮件保留额度后的余量。':'When enabled, check hourly and remind customers with an email and a known authorization expiry. Configure each authorization and its email language individually. Reminders have the lowest priority and only use capacity above the reserve for registration, password recovery, and other mail.',
 '邮件发送上限':'Email sending limits','全站共享':'Shared site-wide','周期':'Period','全站发信上限':'Site-wide sending limit','其他邮件保留至少':'Reserve for other mail','到期提醒最多':'Maximum reminders','每小时':'Hourly','每天':'Daily','保存全站邮件额度':'Save site-wide email limits','刷新用量':'Refresh usage',
 '仅管理员可修改，本站所有客户、邮件任务和服务实例共享同一份额度。':'Only administrators can edit these limits. All customers, mail jobs, and server instances share one site-wide budget.',
 '按邮件服务商分配给本站的实际配额填写。到期提醒只能使用扣除保留额度后的余量；额度修改不会清零已用计数。':'Enter the actual allowance allocated to this site by your email provider. Reminders can only use capacity above the protected reserve. Saving limits keeps existing usage.',
 '统计周期使用 UTC。注册验证、找回密码和修改邮箱优先；交易邮件其次；到期提醒最低。失败发送也计入尝试额度，等待额度不计入失败重试次数。':'Periods use UTC. Registration, password recovery, and email changes have priority, followed by transactions, then expiry reminders. Failed delivery attempts consume quota; waiting does not consume retries.',
 '授权到期提醒':'Authorization expiry reminders','每 1 小时检查一次，邮件始终以最低优先级排队发送。':'Check once per hour. Reminder emails always have the lowest sending priority.','管理邮件发送上限':'Manage email sending limits','启用授权到期提醒':'Enable authorization expiry reminders','首次使用默认关闭；启用前请先在邮件设置中保存全站发送上限和保留额度。':'Disabled by default. Save the site-wide sending limits and protected reserves in email settings before enabling.',
 '提前提醒天数':'Days before expiry','默认邮件语言':'Default email language','授权默认是否发送':'Default authorization preference','默认发送，可逐张关闭':'Send by default; allow individual opt-out','默认不发送，需要逐张开启':'Off by default; enable individually','商家联系邮箱（可选）':'Merchant contact email (optional)','商家自行填写，可留空':'Set explicitly or leave blank',
 '填写 1–90 天，用逗号分隔，最多 10 个节点。每张授权可单独选择提醒开关和客户语言。':'Enter up to 10 unique days from 1–90, separated by commas. Each authorization has its own preference and customer language.',
 '留空时不显示联系方式，也不设置回复邮箱。不会使用管理员注册邮箱或 SMTP 发件邮箱作为商家联系方式。':'Leave blank to omit the contact address and Reply-To. The administrator login and SMTP sender are never used as merchant contact details.',
 '仅提醒正式环境中状态有效、有客户邮箱且有明确到期时间的授权。提前续期按连续已购期限计算；永久、退款作废、暂停或撤销的授权不发送。':'Only active live authorizations with a customer email and known expiry are eligible. Continuous advance renewals extend the deadline. Perpetual, refunded, suspended, and revoked authorizations do not receive reminders.',
 '保存到期提醒设置':'Save expiry reminder settings','客户邮件预览':'Customer email preview','预览语言':'Preview language','预览邮件':'Preview email','发送测试邮件':'Send test email','使用已保存的设置和示例数据。主题及正文明确列出产品、购买套餐和授权策略。':'Preview saved settings with sample data. Both the subject and body identify the product and license policy; the body also names the purchased plan.',
 '到期提醒发送记录':'Expiry reminder history','刷新记录':'Refresh history','购买套餐 / 授权策略':'Purchased plan / license policy','语言 / 节点':'Language / reminder','发送状态':'Delivery status','暂无到期提醒记录。':'No expiry reminders yet.',
 '“已发送”表示邮件服务已接收，不能据此判断已进入客户收件箱。':'Sent means the email provider accepted the message; it does not confirm inbox delivery.',
 '这张授权的到期提醒':'Expiry reminders for this authorization','是否发送到期提醒':'Send expiry reminders','跟随网站默认设置':'Use site default','开启这张授权的到期提醒':'Enable reminders for this authorization','关闭这张授权的到期提醒':'Disable reminders for this authorization','这张授权的邮件语言':'Email language for this authorization','跟随网站默认语言':'Use site default language',
 '只影响当前客户的这张产品授权，仍受网站总开关、全站邮件额度和最低优先级约束。':'Applies to this customer’s authorization only. The site-wide switch, shared email limits, and lowest priority still apply.',
 '测试收件邮箱':'Test recipient email','使用示例数据，主题附带 [TEST]，并遵守全站邮件额度及最低发送优先级。':'Uses sample data and a [TEST] subject prefix, following the shared email budget and lowest priority.','确认发送':'Queue test email'
});
Object.assign(en,{
 '选择现有软件，自动读取当前站点地址、授权产品映射和签名公钥。支持 9 种语言直接传参初始化。':'Select your software to read the store URL, licensing product mapping, and signing public keys. Initialize directly in any of nine languages.',
 '管理销售套餐':'Manage sales plans','接入检查与代码':'Integration checks & code','选择接入目标':'Choose an integration target','软件产品':'Software product','开发语言':'Programming language','环境':'Environment','测试 sandbox':'Sandbox','正式 live':'Live',
 '只安装对应语言的 Launch 接入包。无需手填产品 ID、公钥，也无需生成或下载 JSON 配置文件。':'Install the Launch package for your language. Product IDs and public keys are filled in automatically; no JSON configuration file is needed.',
 '当前商店地址':'Store URL','官方授权服务':'Licensing service','读取产品信息并生成接入代码':'Read product details and generate code','使用 AI 快速接入':'Integrate with AI','，或按开发文档手动编写代码。':', or follow the developer documentation to write your integration.',
 '初始化代码':'Initialization code','Launch 会根据所选软件自动填写参数，代码通过 Connect/connect 直接初始化。缺少套餐映射或公钥时会显示待处理事项。':'Launch fills in the parameters for your software. The code initializes it with Connect/connect. Missing plan mappings or public keys appear as pending tasks.',
 '初始化不等于已授权；真实登录、激活和功能校验仍需验收。':'Initialization does not grant access. Verify actual sign-in, activation, and feature checks.',
 '选择语言和要保护的功能，生成适合现有项目的英文提示词，交给你使用的 AI 编程工具。':'Choose a language and a protected feature to generate an English prompt for the AI coding tool you use with your existing project.',
 '描述项目':'Describe your project','选择语言、平台与功能':'Choose a language, platform, and feature','准备材料':'Prepare the materials','现有工程、接入包与初始化参数':'Existing project, integration package, and initialization parameters','交给 AI':'Hand off to AI','复制提示词，再按清单验收':'Copy the prompt, then verify the checklist','你的项目':'Your project','程序类型':'Application type','桌面程序':'Desktop application','Web 应用（后端接入）':'Web application (backend integration)','后台服务 / CLI':'Service / CLI','运行平台':'Platform','跨平台':'Cross-platform','受保护功能名':'Protected feature ID',
 '使用 Licentivo 策略中的真实功能名；export 只是示例。支持字母、数字、点、下划线和连字符，最多 64 字符。':'Use the actual feature ID from your Licentivo policy; export is an example. Use letters, numbers, dots, underscores, or hyphens, up to 64 characters.',
 '项目说明（选填）':'Project notes (optional)','请用英文填写框架、登录方式和接入位置，最多 600 字符。不要填写密码、管理密钥或客户授权。':'Describe your framework, sign-in flow, and integration points in English, up to 600 characters. Exclude passwords, management keys, and customer licenses.',
 '选择现有软件与环境':'Choose your software and environment','Launch 软件产品':'Launch product','订单与授权环境':'Order and license environment','选择后生成时自动读取该软件已有的授权映射和公钥。无需输入产品 ID 或创建配置文件。':'Generating the prompt reads the selected product’s licensing mapping and public keys. No product IDs or configuration files need to be entered.',
 '生成英文接入提示词':'Generate English integration prompt','交给 AI 的提示词':'Prompt for your AI tool','待生成':'Not generated','可以先生成草稿；选择软件后，自动填入当前网址与产品信息。':'Generate a draft, or select a product to fill in the store URL and product details.','复制提示词':'Copy prompt','下载提示词.txt':'Download prompt.txt','AI 接入提示词':'AI integration prompt','选择项目设置后，点击“生成英文接入提示词”。':'Choose the project settings, then select Generate English integration prompt.',
 '怎样交给 AI 才能快速开始？':'How do I get started with my AI tool?',
 '在 AI 编程工具中打开现有程序工程，并提供 Licentivo Launch 接入包。':'Open your existing project in your AI coding tool and provide the Licentivo Launch integration package.',
 '粘贴提示词。配置已就绪时，提示词会填入当前站点地址、产品 ID 与公钥，AI 直接传给 Launch 接入包，无需生成配置文件。':'Paste the prompt. When configuration is ready, it includes the store URL, product IDs, and public keys for the Launch package. No configuration file is needed.',
 '让 AI 读取对应语言的 README 和示例，再接入现有界面和业务流程。':'Ask your AI tool to read the README and examples for your language, then integrate with your existing interface and business flow.',
 '核对受保护操作确实经过 SDK 校验，完成提示词中的本地测试。支付与实际激活另做测试环境验收。':'Verify that protected operations pass through SDK checks and complete the local tests in the prompt. Verify payments and actual activation separately in the sandbox.',
 '提示词在当前浏览器生成；复制或下载由你操作，本页面不会向 AI 服务发送内容。':'The prompt is generated in your browser. Copy or download it yourself; this page does not send content to an AI service.',
 '已自动填入当前站点、产品映射与公钥。':'The store URL, product mapping, and public keys are filled in.','尚未读取产品配置；可先生成待配置草稿。':'Product configuration has not been read; you can generate a draft first.','参数已自动填写':'Parameters filled in','待配置草稿':'Draft: configuration needed',
 '初始化参数已读取':'Initialization parameters loaded','提示词会包含当前站点地址与对应产品的初始化参数。配置检查不代表支付、激活或功能验收已通过。':'The prompt includes the store URL and product initialization parameters. Configuration checks do not verify payments, activation, or protected features.','查看或重新检查配置':'View or recheck configuration','可以先生成接入草稿':'Start with an integration draft','请选择已有软件；生成时将自动读取站点地址、授权映射和公钥。缺少设置时仅生成标明待完成项的草稿。':'Select an existing product to load the store URL, licensing mapping, and public keys. Missing settings produce a draft with pending tasks.','前往接入检查':'Go to integration checks',
 '可直接使用的初始化代码':'Ready-to-use initialization code','需要先完成以下设置':'Complete these settings first','选择已变化，请重新读取产品信息。':'Your selection changed. Read the product details again.','正在读取并验证…':'Reading and verifying…','地址、产品和公钥已自动填写。将此连接函数加入程序，再接入登录与受保护功能；不要另建配置文件。':'The URL, product IDs, and public keys are filled in. Add this connection function to your application, then integrate sign-in and protected features. No separate configuration file is needed.','复制初始化代码':'Copy initialization code','保存代码':'Save code','生成英文 AI 提示词':'Generate English AI prompt','完整手动开发流程见接入包内':'For the complete manual integration workflow, see','和':'and','。':'.','检查套餐映射':'Check plan mappings','检查 Licentivo 连接':'Check Licentivo connection','初始化代码已复制。':'Initialization code copied.','浏览器未允许自动复制，请选中上方代码手动复制。':'Automatic copying is unavailable. Select the code above and copy it manually.','读取失败，请稍后重试':'Could not read the product details. Try again later.',
 '设置已变化，请重新生成与当前项目一致的提示词。':'Your settings changed. Generate a new prompt for the current project.','已复制。请在 AI 编程工具中粘贴，并提供现有工程和接入包。':'Copied. Paste it into your AI coding tool and provide your existing project and integration package.','浏览器未允许自动复制，已选中文本。请按 Ctrl+C（Mac 为 ⌘C）复制。':'Automatic copying is unavailable. The text is selected; press Ctrl+C (⌘C on Mac) to copy.','请检查项目设置后重试。':'Check your project settings and try again.',
 '请配置 HTTPS 访问地址；内网 HTTP 测试须在“网站与安全”开启 SDK HTTP 测试接入，并选择测试环境':'Configure an HTTPS URL. For internal HTTP testing, enable SDK HTTP testing in Website & security and select the sandbox environment.',
 '商户访问地址有效':'Store URL is valid','该环境还没有已发布套餐，请先在销售套餐中选择 Licentivo 策略并发布':'This environment has no published plans. Select a Licentivo policy in Sales plans and publish the plan.','该产品的历史套餐映射存在冲突，请先核对已购套餐对应的 Licentivo 产品':'Existing plan mappings conflict. Check the Licentivo product associated with the purchased plans.','同一 Launch 产品的套餐映射到了不同 Licentivo 产品，请创建一致的套餐新版本':'Plans for this Launch product map to different Licentivo products. Create consistent plan versions.','无法连接 Licentivo，请检查授权连接后重试':'Could not connect to Licentivo. Check the licensing connection and try again.','Licentivo 连接或管理权限检查未通过，请在授权连接中重新验证':'Licentivo connection or management permission checks failed. Verify the licensing connection again.','授权连接暂不支持自动读取签名公钥，请检查 Licentivo 连接':'The connection cannot read signing public keys automatically. Check the Licentivo connection.','无法自动读取产品签名公钥，请检查 Licentivo 连接和产品签名密钥状态':'Could not read the product signing public keys. Check the Licentivo connection and signing key status.','Licentivo 返回的产品公钥格式无效，暂时无法生成接入代码':'Licentivo returned invalid public keys. Integration code cannot be generated.','已自动读取对应授权产品的签名公钥':'Signing public keys loaded for the mapped product','请先为该软件发布映射到 Licentivo 产品的套餐；接入信息将自动读取':'Publish a plan mapped to a Licentivo product for this software. Integration details will then be loaded automatically.'
});
patterns.push(
 [/^套餐 (.+)：Licentivo 产品与策略版本 (\d+) 已在线验证$/,'Plan $1: Licentivo product and policy version $2 verified online'],
 [/^套餐 (.+) 仅供预览，请完成授权映射并发布可购买版本$/,'Plan $1 is preview-only. Complete the licensing mapping and publish a purchasable version.'],
 [/^套餐 (.+) 缺少 Licentivo 授权映射$/,'Plan $1 has no Licentivo licensing mapping.'],
 [/^套餐 (.+) 的远程策略检查未通过，请检查连接与策略版本；策略有变更时请创建匹配的新版本$/,'Plan $1 failed remote policy checks. Check the connection and policy version, then create a matching plan version if the policy changed.']
);
Object.assign(en,{
 '。你只需维护这一种语言；保存后 DeepL 会在后台自动更新另外九种译文。':'. Maintain this source language; DeepL updates the other nine translations after you save.',
 '当前内容原文：':'Source content: ',
 '每个环境只能启用一个支付供应商。验证并启用后，会自动停用同环境的其他供应商。':'Each environment has one active payment provider. Verifying and enabling a provider disables other providers in the same environment.',
 '商户账号 ID':'Merchant account ID','Webhook 签名密钥':'Webhook signing secret','API 版本':'API version','验证并启用':'Verify and enable','接入文档':'Integration documentation',
 '全站只能启用一个授权系统，所有商品及测试、正式环境统一使用。选择后点击启用生效。':'The store uses one licensing system for all products in both sandbox and live environments. Select a provider, then enable it.',
 'Licentivo 授权策略、SDK 与设备管理':'Licentivo policies, SDK, and device management','已启用':'Enabled','正在配置':'Configuring','自定义授权服务':'Custom licensing service','使用商户自己的授权服务和 SDK':'Use your own licensing service and SDK','Licentivo 授权连接':'Licentivo connection','连接':'Connect to','Licentivo 官网 ↗':'Licentivo website ↗',
 '，保存读写管理 API Key 后，在销售套餐中选择授权策略。':', save a read/write management API key, then select a license policy in Sales plans.','账号授权连接已建立。':'Account licensing connection established.','Licentivo API Key（留空刷新策略）':'Licentivo API key (leave blank to refresh policies)','已加密保存；留空刷新策略':'Encrypted and saved; leave blank to refresh policies',
 '先选择邮件服务，再决定是否要求注册验证。未启用邮件也可以正常注册、登录和购买。':'Choose an email provider, then decide whether registration requires verification. Registration, sign-in, and purchases also work with email disabled.',
 '邮件发送方式':'Email provider','注册时验证邮箱':'Verify email on registration','发送验证链接；验证后才可购买和获取软件凭证。关闭后可直接购买。':'Send a verification link. Customers must verify before purchasing or receiving software credentials. Disable this to allow direct purchases.',
 '发送订单与软件通知':'Send order and software notifications','付款确认、软件授权就绪和退款确认时通知客户。':'Notify customers when payment is confirmed, software licensing is ready, or a refund is confirmed.',
 'SMTP 服务器':'SMTP server','SMTP 账号':'SMTP username','端口':'Port','加密方式':'Encryption','SMTP 密码 / API Key':'SMTP password / API key','发件人邮箱':'Sender email','保存设置':'Save settings','邮件已启用 · 注册需要验证':'Email enabled · Registration verification required','邮件已启用 · 允许直接注册':'Email enabled · Direct registration allowed','邮件未启用 · 允许直接注册':'Email disabled · Direct registration allowed',
 '测试发信':'Test email delivery','收件邮箱':'Recipient email','哪些操作会发送邮件':'When emails are sent','注册验证：':'Registration verification:','启用「注册时验证邮箱」后，注册或重发验证时发送。':'Sent on registration or verification resend when email verification is required.',
 '找回密码、修改邮箱：':'Password recovery and email changes:','启用邮件服务后，客户主动申请时发送确认链接。':'When email is enabled, send a confirmation link at the customer’s request.','付款、软件授权、退款：':'Payments, software licensing, and refunds:','启用「发送订单与软件通知」后，在确认成功时发送。':'Sent after confirmation when order and software notifications are enabled.','发票处理结果：':'Invoice processing results:','启用邮件服务后，开具或拒绝申请时发送。':'When email is enabled, notify customers when an invoice request is issued or rejected.',
 '不启用邮件时，客户可在账号中心查看订单、授权、退款和发票；找回密码或修改邮箱需联系商家。':'With email disabled, customers can view orders, licenses, refunds, and invoices in their account. They must contact the merchant to recover a password or change email.','设置邮件服务':'Set up email delivery','未启用（可选）':'Disabled (optional)','通用 SMTP':'Custom SMTP','隐式 TLS / SMTPS':'Implicit TLS / SMTPS','已加密保存；留空保留':'Encrypted and saved; leave blank to keep',
 '已接入 Licentivo':'Connected to Licentivo','配置授权系统':'Configure licensing','重新读取策略':'Reload policies','授权配置':'License configuration','版本':'Version','历史版本':'Version history','发布测试版':'Publish to sandbox','下架':'Archive',
 '产品界面截图（可选，最多 6 张）':'Product screenshots (optional, up to 6)','添加界面截图':'Add screenshot','移除':'Remove','界面说明（可选，如：工作台主视图）':'Caption (optional, e.g. Main workspace)','尚未添加展示截图。建议上传 1–6 张软件真实运行界面截图（PNG、JPEG、WebP 或 GIF，单张不超过 8 MB），将在公开产品页首屏橱窗展示。':'No screenshots added yet. Upload 1–6 interface screenshots (PNG, JPEG, WebP, or GIF, up to 8 MB each) to showcase on the product page.','设置产品资料、界面截图、平台安装包与发布状态。':'Configure product details, screenshots, platform installers, and publishing status.','介绍、界面截图和功能会显示在公开产品页；不同语言由系统设置中的 DeepL 自动处理。':'The description, screenshots, and features appear on the public product page; DeepL handles translations automatically.','设为推荐套餐（在公开产品页高亮展示）':'Highlight as recommended plan on the product page','推荐':'Recommended','推荐套餐':'Recommended'
});
patterns.push(
 [/^当前启用：(.+)$/,'Active provider: $1'],
 [/^已读取 (\d+) 个产品和 (\d+) 个授权策略。$/,'Catalog loaded: $1 products, $2 license policies.'],
 [/^已读取 (\d+) 个产品、(\d+) 个可用策略。选择策略后，价格类型和授权信息会自动匹配。$/,'Catalog loaded: $1 products, $2 available policies. Selecting a policy matches pricing and licensing settings automatically.'],
 [/^每个套餐先选择所属软件产品。套餐名称请使用 (.+)；保存后会自动翻译。编辑会创建新版本，旧价格不会被改写。$/,'Choose a product for each plan. Enter plan names in $1; translations are generated after saving. Editing creates a new version and preserves previous prices.'],
 [/^重试失败邮件（(\d+)）$/,'Retry failed emails ($1)'],
 [/^待发送 (\d+) 封。测试成功表示邮件服务已接收，请同时检查收件箱。$/,'$1 emails queued. A successful test confirms provider acceptance; also check the inbox.'],
 [/^共 (\d+) 笔订单$/,'$1 orders'],
 [/^已选 (\d+) \/ (\d+)$/,'Selected $1 / $2']
);
Object.assign(en,{
 '工作台':'Workspace','文档管理':'Documents','新建产品':'New product','使用外部软件下载地址':'External installer download URL',
 '完成外部服务配置后，将套餐发布到正式环境':'Publish plans to live after configuring external services',
 'AI 助手':'AI assistant','AI 任务中心':'AI tasks','AI 任务列表':'Task list','AI 定时任务':'Scheduled tasks','AI 模型配置':'Model settings','AI 操作记录':'AI audit log','MCP 接入':'MCP access',
 '外观':'Appearance','跟随系统':'System','浅色':'Light','暗夜':'Dark','灰蓝':'Gray-blue','浅色模式':'Light mode','暗夜模式':'Dark mode','灰蓝模式':'Gray-blue mode',
 '生成式引擎 (GEO)':'Generative Engine (GEO)','AI 副驾':'AI Copilot','打开 AI 副驾':'Open AI Copilot','收起 AI 副驾':'Close AI Copilot',
 '日期范围':'Date range','更多筛选':'More filters','没有符合条件的订单，可调整搜索条件。':'No orders match these filters.','可搜索全部历史订单。订单固定关联购买时的产品和套餐版本。':'Search all historical orders. Orders remain bound to the product and plan version at purchase.',
 '搜索订单':'Search orders','订单编号、客户邮箱或产品名称':'Order ID, customer email, or product name','环境':'Environment','仅待核对':'Needs review only','核对所选付款':'Reconcile selected','核对付款':'Reconcile','产品与套餐 / 订单编号':'Product & plan / Order ID','类型':'Type'
});
const translationCache=new Map();
const translatedTextNodes=new WeakMap();
function translate(value,locale='en'){
 const trim=value.trim();if(!trim)return value;
 const cacheKey=locale+'\0'+trim;
 let mapped=translationCache.get(cacheKey);
 if(mapped===undefined){
  const localized=interfaceText(trim,locale);
  if(localized!==trim)mapped=localized;
  else if(!String(locale).toLowerCase().startsWith('zh')){
   if(en[trim])mapped=en[trim];
   else{for(const [pattern,replacement]of patterns)if(pattern.test(trim)){mapped=trim.replace(pattern,replacement);break}}
  }
  if(mapped===undefined)mapped=trim;
  if(translationCache.size>4000)translationCache.clear();
  translationCache.set(cacheKey,mapped);
 }
 return mapped===trim?value:value.replace(trim,mapped);
}
const ADMIN_SURFACE_SELECTOR='.workspace,.sidebar,.workspace-account,.mobile-workspace-bar';
function translateSurface(surface,locale){
 const walker=document.createTreeWalker(surface,NodeFilter.SHOW_TEXT);let node;
 while((node=walker.nextNode())){
  const current=node.nodeValue;
  if(!current||!current.trim())continue;
  const memo=translatedTextNodes.get(node);
  if(memo&&memo.locale===locale&&memo.value===current)continue;
  const parent=node.parentElement;
  if(!parent||parent.closest('script,style,textarea,code,[data-user-content]'))continue;
  if(parent.closest('td')&&!parent.closest('button,a,.pill,label,summary,.order-status,.customer-sync,[colspan]'))continue;
  const next=translate(current,locale);
  if(next!==current)node.nodeValue=next;
  translatedTextNodes.set(node,{locale,value:node.nodeValue});
 }
 const elements=surface.matches?.('[placeholder],[aria-label],[data-label],[title]')?[surface,...surface.querySelectorAll('[placeholder],[aria-label],[data-label],[title]')]:surface.querySelectorAll?.('[placeholder],[aria-label],[data-label],[title]')||[];
 for(const element of elements)for(const attr of ['placeholder','aria-label','data-label','title']){const value=element.getAttribute(attr);if(value){const translated=translate(value,locale);if(translated!==value)element.setAttribute(attr,translated)}}
}
export function translateAdminNodes(nodes,locale){
 if(!locale||locale==='zh-CN')return;
 const targets=new Set();
 for(const raw of nodes){
  if(!raw||!raw.isConnected)continue;
  if(raw.nodeType===3){
   const parent=raw.parentElement;
   if(parent?.closest(ADMIN_SURFACE_SELECTOR))targets.add(parent);
   continue;
  }
  if(raw.nodeType!==1)continue;
  if(raw.matches(ADMIN_SURFACE_SELECTOR)||raw.closest(ADMIN_SURFACE_SELECTOR))targets.add(raw);
  else for(const child of raw.querySelectorAll(ADMIN_SURFACE_SELECTOR))targets.add(child);
 }
 for(const target of targets)translateSurface(target,locale);
}
export function translateAdmin(root,locale){
 if(!locale||locale==='zh-CN')return;
 const surfaces=[...root.querySelectorAll(ADMIN_SURFACE_SELECTOR)];
 for(const surface of surfaces)translateSurface(surface,locale);
}
