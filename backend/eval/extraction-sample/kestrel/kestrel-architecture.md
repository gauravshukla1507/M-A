# Kestrel Logistics Platform — Architecture Overview

## Hosting
Each enterprise customer runs on a dedicated single-tenant stack in our own data centre in Leeds. There are 63 stacks today. Upgrades are rolled out stack by stack and take roughly six weeks per release.

## Application
The route-optimisation engine is written in Java 8 and depends on Apache Struts 2.3, which reached end of life in 2019. The dispatcher UI is AngularJS 1.5.

## Data
Customer shipment data is replicated nightly to a reporting database. The reporting database is not encrypted at rest.

## Team
The route-optimisation engine is maintained by two engineers; one of them wrote 80% of the code since 2015.
