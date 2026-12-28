# Consumidores

Cada linha é uma necessidade real de um projeto consumidor, com o nome neutro dele. Uma funcionalidade só entra quando cita uma destas linhas e o caso do e2e que a prova; o `scripts/check-consumer.sh` confere isso no PR ([ADR 0027](adr/0027-verificador-de-consumidor.md)). O id não se repete e não muda depois de citado.

| id | projeto | necessidade | marco |
|---|---|---|---|
| app-a-site | app-a | site `.test` com cadeado | M1 |
| app-a-redis | app-a | redis 7 ou 8 | M1 |
| app-a-node | app-a | node 22 | M1 |
| app-a-check | app-a | preflight só leitura | M1 |
| app-a-cofre | app-a | `.env` do time pelo cofre | M2 |
