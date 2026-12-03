package main

import "strings"

// Built-in word lists and templates. Everything the seeder writes comes from
// here and the seeded math/rand source, so a given -seed always produces the
// same career (relative to today's date).

type tagDef struct {
	name   string
	colour string
}

// Tag colours must be exactly #rrggbb: the column is VARCHAR(7).
var tagDefs = []tagDef{
	{"payments", "#2f6f5e"}, {"platform", "#3b5b92"}, {"mentoring", "#a05a2c"},
	{"incident-response", "#b23a48"}, {"hiring", "#6a4c93"}, {"observability", "#1f7a8c"},
	{"performance", "#c97c10"}, {"security", "#7d2e2e"}, {"accessibility", "#2d6a4f"},
	{"cost-optimisation", "#8c6d1f"}, {"developer-experience", "#4a6fa5"}, {"data-pipeline", "#386641"},
	{"migration", "#9c4f96"}, {"api-design", "#3d5a80"}, {"public-speaking", "#d1495b"},
	{"writing", "#5e548e"}, {"open-source", "#2a9d8f"}, {"customer-facing", "#e07a5f"},
	{"cross-team", "#6d597a"}, {"architecture", "#355070"}, {"reliability", "#bc4749"},
	{"onboarding", "#588157"}, {"compliance", "#7f5539"}, {"frontend", "#0077b6"},
	{"leadership", "#9d0208"},
}

type companyDef struct {
	name     string
	location string
	currency string
	equity   bool
	remote   bool
	bonus    bool
}

var companies = []companyDef{
	{"Ocado Technology", "Hatfield", "GBP", false, false, true},
	{"Monzo", "London", "GBP", true, false, false},
	{"Sky", "Osterley, London", "GBP", false, false, true},
	{"BBC", "Salford, Greater Manchester", "GBP", false, false, false},
	{"Government Digital Service", "London", "GBP", false, false, false},
	{"Skyscanner", "Edinburgh", "GBP", true, false, true},
	{"Deliveroo", "London", "GBP", true, false, true},
	{"Wise", "London", "GBP", true, false, false},
	{"Octopus Energy", "London", "GBP", true, false, true},
	{"Arm", "Cambridge", "GBP", true, false, true},
	{"BT Group", "Ipswich", "GBP", false, false, true},
	{"Rightmove", "Milton Keynes", "GBP", false, false, true},
	{"Auto Trader UK", "Manchester", "GBP", false, false, true},
	{"Sage", "Newcastle upon Tyne", "GBP", false, false, true},
	{"Admiral Group", "Cardiff", "GBP", false, false, true},
	{"Northwind Logistics", "Leeds", "GBP", false, false, true},
	{"Harbourline Analytics", "Bristol", "GBP", true, false, false},
	{"Kestrel Health", "Glasgow", "GBP", false, false, false},
	{"GitLab", "Remote", "USD", true, true, false},
	{"Automattic", "Remote", "USD", false, true, false},
	{"Hotjar", "Remote", "EUR", false, true, true},
}

// careerLadder is the main-track progression, indexed by level.
var careerLadder = []string{
	"Graduate Software Engineer",
	"Junior Software Engineer",
	"Software Engineer",
	"Software Engineer II",
	"Senior Software Engineer",
	"Lead Software Engineer",
	"Staff Engineer",
	"Senior Staff Engineer",
	"Principal Engineer",
	"Head of Engineering",
}

// ladderSalary is the annual base in today's pounds for each ladder level.
var ladderSalary = []int64{26000, 30000, 38000, 46000, 62000, 75000, 92000, 105000, 120000, 140000}

var lateralSuffixes = []string{" (Platform)", " (Payments)", " (Data)", " (Developer Experience)", " (Infrastructure)"}

var responsibilityLines = []string{
	"Owned the design and delivery of {system} end to end, from discovery to production support.",
	"Ran the weekly architecture review for the {team} team and kept the decision log up to date.",
	"Mentored {num} engineers through structured pairing and fortnightly one to ones.",
	"Led on call for {system}, including runbooks, alert tuning and blameless post incident reviews.",
	"Worked with product and design to shape the roadmap for {feature}.",
	"Introduced contract testing between {system} and its consumers.",
	"Drove the move from a monolith to independently deployable services for {system}.",
	"Set coding standards and review guidelines for {tech} across the department.",
	"Partnered with the security team on threat modelling and penetration test remediation.",
	"Interviewed candidates and redesigned the technical exercise to be fairer and shorter.",
	"Maintained the CI pipeline and cut average build time for {system}.",
	"Represented engineering at quarterly planning with the leadership team.",
	"Built internal tooling in {tech} that the support team used daily.",
	"Coordinated releases with operations, legal and customer support.",
	"Managed a team of {num} engineers, including hiring, performance reviews and career plans.",
	"Set the technical strategy for {system} and secured budget for the work.",
}

var jobNotes = []string{
	"Left for a broader remit and a shorter commute.",
	"Learnt more here about stakeholder management than about code.",
	"Great team, but the company froze hiring and the roadmap stalled.",
	"Would push harder for an on call allowance next time.",
	"Promoted after leading the {system} migration.",
	"The first role where I had real ownership of production.",
	"Moved on after a reorganisation merged our team into another division.",
	"Negotiated a four day week for the last six months.",
}

var winCategories = []string{
	"shipped_feature", "positive_feedback", "process_improvement",
	"cost_saving", "leadership_moment", "general",
	"project", "publication", "membership",
}

var winCategoryWeights = []int{22, 18, 12, 7, 10, 12, 11, 4, 4}

var winTitles = map[string][]string{
	"shipped_feature": {
		"Shipped {feature} to all customers",
		"Launched {feature} behind a feature flag and rolled it out to 100%",
		"Released the new {feature} for {org}",
		"Delivered {feature} two weeks ahead of the agreed date",
		"Rebuilt {feature} on {tech}",
	},
	"positive_feedback": {
		"{person} praised my write up of the {system} incident",
		"Kind note from {person} after the {event}",
		"Customer feedback called out {feature} by name",
		"{person} thanked me for unblocking the {team} team",
		"Peer review highlighted my mentoring on {system}",
	},
	"process_improvement": {
		"Cut deployment time for {system} by {pct}%",
		"Introduced a lightweight RFC process for the {team} team",
		"Automated the release checklist for {system}",
		"Reduced flaky tests in {system} by {pct}%",
		"Rewrote the on call runbook for {system}",
	},
	"cost_saving": {
		"Saved {money} a year by rightsizing {system}",
		"Removed an unused vendor contract worth {money}",
		"Cut cloud spend on {system} by {pct}%",
		"Moved {system} to reserved capacity, saving {money}",
	},
	"leadership_moment": {
		"Led the incident bridge for the {system} outage",
		"Ran the {team} team's quarterly planning",
		"Stepped in as acting manager for the {team} team",
		"Facilitated the retrospective after the {event}",
		"Onboarded {num} new starters to the {team} team",
	},
	"general": {
		"Paired with {person} on {system}",
		"Wrote up the design notes for {feature}",
		"Closed {num} long standing bugs in {system}",
		"Tidied up the {system} documentation",
		"Helped {org} prepare for the audit",
	},
	"project": {
		"Completed the {system} migration",
		"Finished phase {num} of the {feature} programme",
		"Delivered the {system} discovery with {org}",
		"Wrapped up the {tech} upgrade across {num} services",
	},
	"publication": {
		"Published a blog post on {tech} in production",
		"Gave a talk on {system} at {event}",
		"Wrote an internal guide to {tech}",
		"Recorded a podcast episode about {feature}",
	},
	"membership": {
		"Joined the {org} working group",
		"Became a member of the BCS",
		"Elected to the {org} engineering guild steering group",
		"Joined the programme committee for {event}",
	},
}

var fillers = map[string][]string{
	"{feature}": {
		"saved searches", "two factor login", "bulk export", "dark mode", "the onboarding wizard",
		"usage based billing", "the audit log", "single sign on", "the mobile checkout", "offline mode",
		"real time notifications", "the reporting dashboard", "the referral scheme", "account recovery",
		"multi currency pricing", "the public API", "scheduled reports", "role based access",
	},
	"{system}": {
		"the payments service", "the search index", "the notification pipeline", "the identity platform",
		"the data warehouse", "the order service", "the CI runners", "the pricing engine",
		"the event bus", "the customer API", "the reconciliation job", "the content store",
		"the ledger", "the recommendations service", "the feature flag service",
	},
	"{team}": {
		"Payments", "Platform", "Growth", "Checkout", "Identity", "Data", "Mobile", "Core Banking",
		"Customer Experience", "Infrastructure", "Search", "Trust and Safety",
	},
	"{tech}": {
		"Go", "PostgreSQL", "Kubernetes", "Terraform", "TypeScript", "React", "Kafka", "Rust",
		"OpenTelemetry", "AWS Lambda", "gRPC", "Python", "Redis", "GitHub Actions",
	},
	"{person}": {
		"my manager", "the CTO", "the head of product", "a principal engineer", "the support lead",
		"our largest customer", "the operations director", "a new starter", "the security team",
	},
	"{event}": {
		"the Black Friday peak", "the quarterly business review", "LeedsJS", "GopherCon UK",
		"the company all hands", "the regulator visit", "the platform offsite", "Lead Dev London",
	},
	"{org}": {
		"the finance team", "the risk committee", "the London office", "our partner bank",
		"the accessibility guild", "the architecture forum", "the platform guild", "the data council",
	},
	"{pct}":   {"12", "18", "25", "30", "40", "55", "60", "70"},
	"{num}":   {"2", "3", "4", "5", "6", "8", "12"},
	"{money}": {"£8,000", "£14,500", "£22,000", "£40,000", "£65,000", "£120,000"},
}

var fillerOrder = []string{"{feature}", "{system}", "{team}", "{tech}", "{person}", "{event}", "{org}", "{pct}", "{num}", "{money}"}

var descriptionSentences = []string{
	"The work started as a small spike and grew once we saw the impact.",
	"I wrote the proposal, got sign off from the architecture forum and led the delivery.",
	"We rolled it out gradually behind a flag and watched the error budget closely.",
	"Support tickets on this area dropped noticeably in the following month.",
	"The hardest part was agreeing the data model with three different teams.",
	"I paired with two junior engineers throughout, which slowed us slightly but paid off.",
	"Latency at the 95th percentile fell from around 800ms to under 200ms.",
	"Finance confirmed the saving in the next quarterly review.",
	"I kept a running decision log so the context would survive any handover.",
	"There was a tense week when the vendor changed their API without notice.",
	"Customers had been asking for this for over a year.",
	"I presented the results at the engineering all hands.",
	"We found and fixed two latent bugs along the way.",
	"The rollback plan was never needed, but writing it surfaced a gap in our backups.",
	"Feedback from the pilot group shaped the final version considerably.",
	"This unblocked the mobile team's roadmap for the rest of the quarter.",
	"I made a point of documenting the trade offs we rejected, not just the one we chose.",
	"Accessibility testing with a screen reader user changed several of our assumptions.",
	"The change was small in code but large in organisational effort.",
	"On reflection, I should have involved the support team earlier.",
}

var certDefs = []struct{ name, provider string }{
	{"AWS Certified Cloud Practitioner", "Amazon Web Services"},
	{"AWS Certified Solutions Architect Associate", "Amazon Web Services"},
	{"AWS Certified Solutions Architect Professional", "Amazon Web Services"},
	{"AWS Certified Developer Associate", "Amazon Web Services"},
	{"AWS Certified SysOps Administrator Associate", "Amazon Web Services"},
	{"AWS Certified DevOps Engineer Professional", "Amazon Web Services"},
	{"AWS Certified Security Specialty", "Amazon Web Services"},
	{"AWS Certified Database Specialty", "Amazon Web Services"},
	{"Microsoft Certified: Azure Fundamentals", "Microsoft"},
	{"Microsoft Certified: Azure Administrator Associate", "Microsoft"},
	{"Microsoft Certified: Azure Developer Associate", "Microsoft"},
	{"Microsoft Certified: Azure Solutions Architect Expert", "Microsoft"},
	{"Google Cloud Associate Cloud Engineer", "Google Cloud"},
	{"Google Cloud Professional Cloud Architect", "Google Cloud"},
	{"Google Cloud Professional Data Engineer", "Google Cloud"},
	{"Certified Kubernetes Administrator (CKA)", "The Linux Foundation"},
	{"Certified Kubernetes Application Developer (CKAD)", "The Linux Foundation"},
	{"Certified Kubernetes Security Specialist (CKS)", "The Linux Foundation"},
	{"HashiCorp Certified: Terraform Associate", "HashiCorp"},
	{"HashiCorp Certified: Vault Associate", "HashiCorp"},
	{"Linux Professional Institute LPIC-1", "Linux Professional Institute"},
	{"Red Hat Certified System Administrator (RHCSA)", "Red Hat"},
	{"Red Hat Certified Engineer (RHCE)", "Red Hat"},
	{"CompTIA Security+", "CompTIA"},
	{"CompTIA Network+", "CompTIA"},
	{"CompTIA Linux+", "CompTIA"},
	{"CompTIA Cloud+", "CompTIA"},
	{"CISSP", "ISC2"},
	{"CCSP", "ISC2"},
	{"Certified Ethical Hacker (CEH)", "EC-Council"},
	{"OSCP", "OffSec"},
	{"PRINCE2 Foundation", "PeopleCert"},
	{"PRINCE2 Practitioner", "PeopleCert"},
	{"ITIL 4 Foundation", "PeopleCert"},
	{"Professional Scrum Master I (PSM I)", "Scrum.org"},
	{"Professional Scrum Product Owner I (PSPO I)", "Scrum.org"},
	{"Certified ScrumMaster (CSM)", "Scrum Alliance"},
	{"PMP", "Project Management Institute"},
	{"APM Project Fundamentals Qualification", "Association for Project Management"},
	{"BCS Foundation Certificate in Business Analysis", "BCS"},
	{"BCS Certificate in Software Testing (ISTQB Foundation)", "BCS"},
	{"ISTQB Advanced Test Analyst", "ISTQB"},
	{"Cisco CCNA", "Cisco"},
	{"Databricks Certified Data Engineer Associate", "Databricks"},
	{"Snowflake SnowPro Core", "Snowflake"},
	{"MongoDB Associate Developer", "MongoDB"},
	{"Oracle Certified Professional: Java SE 17 Developer", "Oracle"},
	{"GitHub Actions Certification", "GitHub"},
	{"GitHub Advanced Security Certification", "GitHub"},
	{"Prometheus Certified Associate", "The Linux Foundation"},
	{"Certified Argo Project Associate", "The Linux Foundation"},
	{"Cyber Essentials Plus Assessor", "IASME"},
	{"ISO/IEC 27001 Lead Implementer", "PECB"},
	{"Google UX Design Certificate", "Google"},
	{"IAAP Certified Professional in Accessibility Core Competencies", "IAAP"},
	{"Chartered IT Professional (CITP)", "BCS"},
	{"ILM Level 5 Certificate in Leadership and Management", "ILM"},
	{"CMI Level 7 Certificate in Strategic Management", "Chartered Management Institute"},
	{"Mental Health First Aider", "MHFA England"},
	{"First Aid at Work", "St John Ambulance"},
	{"Confluent Certified Developer for Apache Kafka", "Confluent"},
	{"Elastic Certified Engineer", "Elastic"},
	{"Datadog Fundamentals", "Datadog"},
	{"Cloudflare Zero Trust Certification", "Cloudflare"},
	{"FinOps Certified Practitioner", "FinOps Foundation"},
	{"TOGAF 10 Foundation", "The Open Group"},
	{"Certified SAFe Agilist", "Scaled Agile"},
	{"Salesforce Certified Platform Developer I", "Salesforce"},
	{"Stripe Certified Professional Developer", "Stripe"},
	{"Microsoft Certified: Security Operations Analyst Associate", "Microsoft"},
}

var studyNotes = []string{
	"Working through the official study guide, two chapters a week.",
	"Booked onto the instructor led course in March. Practice exams scoring around 70%.",
	"Weak areas: networking and IAM policy evaluation. Need more hands on labs.",
	"Using the A Cloud Guru course plus Tutorials Dojo practice tests.",
	"Employer is covering the exam fee if I pass by the end of the financial year.",
	"Study group meets on Thursday lunchtimes. Notes in the shared drive.",
	"Exam booked at the Pearson VUE centre in Manchester. Bring two forms of ID.",
	"Renewal requires 40 CPD hours over three years. Logged 18 so far.",
}

// skillDefs is "Name|Category". Categories match the app's skill catalogue so
// the UI groups them consistently. Names must stay unique (UNIQUE(user_id, name)).
const skillDefs = `Go|Programming Languages
Python|Programming Languages
TypeScript|Programming Languages
JavaScript|Programming Languages
Rust|Programming Languages
Java|Programming Languages
Kotlin|Programming Languages
C#|Programming Languages
C++|Programming Languages
Ruby|Programming Languages
PHP|Programming Languages
Scala|Programming Languages
Elixir|Programming Languages
Swift|Programming Languages
Bash|Programming Languages
SQL|Programming Languages
Haskell|Programming Languages
Lua|Programming Languages
React|Frameworks & Libraries
Next.js|Frameworks & Libraries
Vue.js|Frameworks & Libraries
Angular|Frameworks & Libraries
Svelte|Frameworks & Libraries
Django|Frameworks & Libraries
Flask|Frameworks & Libraries
FastAPI|Frameworks & Libraries
Ruby on Rails|Frameworks & Libraries
Spring Boot|Frameworks & Libraries
.NET|Frameworks & Libraries
Gin|Frameworks & Libraries
Express.js|Frameworks & Libraries
TanStack Query|Frameworks & Libraries
Tailwind CSS|Frameworks & Libraries
Node.js|Web Technologies
HTML|Web Technologies
CSS|Web Technologies
REST API Design|Web Technologies
GraphQL|Web Technologies
gRPC|Web Technologies
WebSockets|Web Technologies
OAuth 2.0|Web Technologies
OpenAPI|Web Technologies
Web Performance|Web Technologies
Progressive Web Apps|Web Technologies
PostgreSQL|Databases
MySQL|Databases
Redis|Databases
MongoDB|Databases
DynamoDB|Databases
Elasticsearch|Databases
Cassandra|Databases
SQLite|Databases
ClickHouse|Databases
Query Optimisation|Databases
Database Migrations|Databases
AWS|Cloud & Infrastructure
Microsoft Azure|Cloud & Infrastructure
Google Cloud Platform|Cloud & Infrastructure
Terraform|Cloud & Infrastructure
Pulumi|Cloud & Infrastructure
Ansible|Cloud & Infrastructure
CloudFormation|Cloud & Infrastructure
Serverless Architecture|Cloud & Infrastructure
Cloudflare Workers|Cloud & Infrastructure
Hetzner Cloud|Cloud & Infrastructure
FinOps|Cloud & Infrastructure
Docker|DevOps & CI/CD
Kubernetes|DevOps & CI/CD
Helm|DevOps & CI/CD
Argo CD|DevOps & CI/CD
GitHub Actions|DevOps & CI/CD
GitLab CI|DevOps & CI/CD
Jenkins|DevOps & CI/CD
Prometheus|DevOps & CI/CD
Grafana|DevOps & CI/CD
OpenTelemetry|DevOps & CI/CD
Site Reliability Engineering|DevOps & CI/CD
Incident Management|DevOps & CI/CD
Release Engineering|DevOps & CI/CD
Chaos Engineering|DevOps & CI/CD
Linux|Operating Systems
macOS|Operating Systems
Windows Server|Operating Systems
TCP/IP|Networking
DNS|Networking
Load Balancing|Networking
VPN Configuration|Networking
Threat Modelling|Security
Application Security|Security
Penetration Testing|Security
Secrets Management|Security
Identity and Access Management|Security
OWASP Top 10|Security
Security Incident Response|Security
Cryptography|Security
Unit Testing|Testing & QA
Integration Testing|Testing & QA
Contract Testing|Testing & QA
End to End Testing|Testing & QA
Playwright|Testing & QA
Load Testing|Testing & QA
Test Driven Development|Testing & QA
Accessibility Testing|Testing & QA
Apache Kafka|Data & Analytics
Apache Spark|Data & Analytics
dbt|Data & Analytics
Data Modelling|Data & Analytics
ETL Pipelines|Data & Analytics
Looker|Data & Analytics
Power BI|Data & Analytics
Data Visualisation|Data & Analytics
Machine Learning|AI & Machine Learning
Natural Language Processing|AI & Machine Learning
MLOps|AI & Machine Learning
PyTorch|AI & Machine Learning
Recommendation Systems|AI & Machine Learning
React Native|Mobile Development
iOS Development|Mobile Development
Android Development|Mobile Development
Flutter|Mobile Development
Figma|Design
User Research|Design
Design Systems|Design
Information Architecture|Design
Agile Methodologies|Project Management
Scrum|Project Management
Kanban|Project Management
Roadmap Planning|Project Management
Risk Management|Project Management
Stakeholder Management|Project Management
OKRs|Project Management
Budget Planning|Finance & Accounting
Vendor Management|Logistics & Supply Chain
Technical Writing|Marketing & Communications
Public Speaking|Marketing & Communications
Developer Relations|Marketing & Communications
Mentoring|Soft Skills
Coaching|Soft Skills
Negotiation|Soft Skills
Conflict Resolution|Soft Skills
Giving Feedback|Soft Skills
Facilitation|Soft Skills
Decision Making|Soft Skills
Systems Thinking|Soft Skills
Hiring and Interviewing|Human Resources
Performance Management|Human Resources
Career Development Planning|Human Resources
Team Building|Human Resources
Distributed Systems|Cloud & Infrastructure
Event Driven Architecture|Cloud & Infrastructure
Domain Driven Design|Frameworks & Libraries
Microservices|Cloud & Infrastructure
Caching Strategies|Databases
GDPR Compliance|Legal
PCI DSS|Legal
Open Banking APIs|Finance & Accounting
Payment Systems|Finance & Accounting
Technical Due Diligence|Project Management
Architecture Decision Records|Project Management
Code Review|Testing & QA
Pair Programming|Soft Skills
Teaching|Education & Training
Workshop Design|Education & Training`

func parseSkillDefs() [][2]string {
	var out [][2]string
	for _, line := range strings.Split(skillDefs, "\n") {
		name, cat, ok := strings.Cut(strings.TrimSpace(line), "|")
		if ok && name != "" {
			out = append(out, [2]string{name, cat})
		}
	}
	return out
}

var skillNotes = []string{
	"Used daily for the last few years.",
	"Comfortable in production, still learning the internals.",
	"Rusty. Last used seriously a few years ago.",
	"Taught an internal course on this.",
	"Want to go deeper here over the next year.",
	"Picked up during the platform migration.",
}

var applicationCompanies = []string{
	"Revolut", "Checkout.com", "GoCardless", "Zopa", "Trainline", "Just Eat Takeaway.com",
	"ASOS", "THG", "Marks & Spencer", "John Lewis Partnership", "Tesco Technology",
	"Sainsbury's Tech", "Lloyds Banking Group", "NatWest Group", "Nationwide Building Society",
	"Experian", "Rolls-Royce", "Google DeepMind", "Darktrace", "Cleo", "Thought Machine",
	"Snyk", "Multiverse", "Depop", "Gousto", "Cuvva", "Paddle", "Pleo", "Spotify",
	"Shopify", "Elastic", "Canonical", "Grafana Labs", "Cloudflare", "Datadog", "Stripe",
	"Intercom", "Personio", "Kraken Technologies", "Bloomberg", "Ministry of Justice Digital",
	"HMRC Digital", "NHS England", "Met Office", "Ordnance Survey", "Dyson", "Bumble",
	"Lendable", "Marshmallow", "Tide",
}

var applicationTitles = []string{
	"Senior Software Engineer", "Senior Backend Engineer", "Staff Engineer", "Staff Software Engineer, Platform",
	"Principal Engineer", "Principal Software Engineer, Payments", "Engineering Manager",
	"Senior Engineering Manager", "Head of Engineering", "Head of Platform", "Director of Engineering",
	"Lead Developer", "Tech Lead, Data Platform", "Senior Site Reliability Engineer", "Solutions Architect",
	"Founding Engineer", "VP Engineering",
}

var applicationSources = []string{
	"LinkedIn", "Referral", "Company website", "Recruiter (agency)", "Recruiter (in house)",
	"Welcome to the Jungle", "Hacker News Who's Hiring", "CWJobs", "Indeed", "Glassdoor",
	"Totaljobs", "Conference", "Former colleague", "Civil Service Jobs",
}

var applicationLocations = []string{
	"London", "Manchester", "Edinburgh", "Bristol", "Leeds", "Cambridge", "Glasgow",
	"Birmingham", "Cardiff", "Newcastle upon Tyne", "Remote, UK", "Remote, Europe", "Belfast",
}

var applicationNotes = []string{
	"Recruiter reached out. Team is rebuilding the ledger in Go.",
	"Take home exercise, four hours. Feedback promised within a week.",
	"Hiring manager was ex Monzo. Good conversation about on call culture.",
	"Second round is a system design interview with two staff engineers.",
	"Offer below expectations. Countered with the market data from Levels.fyi.",
	"Rejected after final round. Feedback: wanted more people management experience.",
	"Ghosted after the screen. Chased once.",
	"Four day week and a learning budget of £2,000.",
	"Asked about the on call rota and incident load. Answers were vague.",
	"Strong mission but the equity terms need a closer look.",
	"Referral from a former colleague on the Platform team.",
	"",
}

var winIntros = []string{
	"This period I focused on reliability and on growing the people around me.",
	"A summary of what I delivered, what I learnt and where I helped others this period.",
	"The main theme of this period was the platform migration, alongside steady product delivery.",
	"",
}

var packetGoals = []string{
	"Next period: lead the design of the new billing platform and mentor two engineers towards promotion.",
	"Reduce incident count on the payments path by half and publish one external talk.",
	"Step into a formal people management role and run the hiring loop for the team.",
	"",
}
