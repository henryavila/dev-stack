#!/usr/bin/env bash
# A saída real do e2e/linux/run.sh, para o consumer-job-real_test.sh: a do e2e do
# M1-27, de 2026-12-28, da primeira linha da suíte à última do run.sh. É dado
# copiado, e não texto escrito à mão: quem a trocar põe outra saída inteira.

# Lida pelo consumer-job_test.sh.
export REAL_OUTPUT
IFS= read -r -d '' REAL_OUTPUT << 'EOF'
=== RUN   TestSuite
=== RUN   TestSuite/version_json
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/version_json
        --- PASS: TestSuiteCase (0.02s)
            --- PASS: TestSuiteCase/version_json (0.00s)
        PASS
        
=== RUN   TestSuite/comando_desconhecido
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/comando_desconhecido
        --- PASS: TestSuiteCase (0.01s)
            --- PASS: TestSuiteCase/comando_desconhecido (0.00s)
        PASS
        
=== RUN   TestSuite/fixture_real_fs
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/fixture_real_fs
        --- PASS: TestSuiteCase (0.01s)
            --- PASS: TestSuiteCase/fixture_real_fs (0.00s)
        PASS
        
=== RUN   TestSuite/writefile_disco_cheio
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/writefile_disco_cheio
        --- PASS: TestSuiteCase (0.01s)
            --- PASS: TestSuiteCase/writefile_disco_cheio (0.00s)
        PASS
        
=== RUN   TestSuite/unit_de_usuario
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/unit_de_usuario
        --- PASS: TestSuiteCase (0.25s)
            --- PASS: TestSuiteCase/unit_de_usuario (0.24s)
        PASS
        
=== RUN   TestSuite/bwrap
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/bwrap
        --- PASS: TestSuiteCase (0.24s)
            --- PASS: TestSuiteCase/bwrap (0.23s)
        PASS
        
=== RUN   TestSuite/sudo_negado
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/sudo_negado
        --- PASS: TestSuiteCase (0.02s)
            --- PASS: TestSuiteCase/sudo_negado (0.01s)
        PASS
        
e2e/suite: ambiente container: 7 casos executados
--- PASS: TestSuite (0.68s)
    --- PASS: TestSuite/version_json (0.03s)
    --- PASS: TestSuite/comando_desconhecido (0.04s)
    --- PASS: TestSuite/fixture_real_fs (0.03s)
    --- PASS: TestSuite/writefile_disco_cheio (0.03s)
    --- PASS: TestSuite/unit_de_usuario (0.26s)
    --- PASS: TestSuite/bwrap (0.25s)
    --- PASS: TestSuite/sudo_negado (0.04s)
=== RUN   TestSuiteCase
--- PASS: TestSuiteCase (0.00s)
=== RUN   TestCaseLines
=== RUN   TestCaseLines/passa
=== RUN   TestCaseLines/sem_consumidor
=== RUN   TestCaseLines/falha
=== RUN   TestCaseLines/subteste_falha
=== RUN   TestCaseLines/limpeza_falha
=== RUN   TestCaseLines/pulado
=== RUN   TestCaseLines/panico
=== RUN   TestCaseLines/panico_na_limpeza
=== RUN   TestCaseLines/paralelo_falha
=== RUN   TestCaseLines/sai_com_zero
=== RUN   TestCaseLines/filho_nao_roda
=== RUN   TestCaseLines/neto_segura_a_saida
=== RUN   TestCaseLines/forja
=== RUN   TestCaseLines/id_com_caixa
=== RUN   TestCaseLines/id_com_quebra
=== RUN   TestCaseLines/id_vazio
=== RUN   TestCaseLines/id_repetido
=== RUN   TestCaseLines/nome_com_espaço
=== RUN   TestCaseLines/depois
--- PASS: TestCaseLines (1.19s)
    --- PASS: TestCaseLines/passa (0.04s)
    --- PASS: TestCaseLines/sem_consumidor (0.05s)
    --- PASS: TestCaseLines/falha (0.04s)
    --- PASS: TestCaseLines/subteste_falha (0.04s)
    --- PASS: TestCaseLines/limpeza_falha (0.06s)
    --- PASS: TestCaseLines/pulado (0.04s)
    --- PASS: TestCaseLines/panico (0.05s)
    --- PASS: TestCaseLines/panico_na_limpeza (0.05s)
    --- PASS: TestCaseLines/paralelo_falha (0.04s)
    --- PASS: TestCaseLines/sai_com_zero (0.05s)
    --- PASS: TestCaseLines/filho_nao_roda (0.04s)
    --- PASS: TestCaseLines/neto_segura_a_saida (0.55s)
    --- PASS: TestCaseLines/forja (0.05s)
    --- PASS: TestCaseLines/id_com_caixa (0.01s)
    --- PASS: TestCaseLines/id_com_quebra (0.01s)
    --- PASS: TestCaseLines/id_vazio (0.01s)
    --- PASS: TestCaseLines/id_repetido (0.02s)
    --- PASS: TestCaseLines/nome_com_espaço (0.01s)
    --- PASS: TestCaseLines/depois (0.01s)
=== RUN   TestCaseLinesChild
--- PASS: TestCaseLinesChild (0.00s)
=== RUN   TestLinesCase
--- PASS: TestLinesCase (0.00s)
PASS
=== RUN   TestSuite
=== RUN   TestSuite/fixture_validate
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/fixture_validate
        --- PASS: TestSuiteCase (0.02s)
            --- PASS: TestSuiteCase/fixture_validate (0.01s)
        PASS
        
=== RUN   TestSuite/site_com_cadeado
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/site_com_cadeado
        --- PASS: TestSuiteCase (44.50s)
            --- PASS: TestSuiteCase/site_com_cadeado (44.49s)
        PASS
        
caso container-dono/site_com_cadeado consumidores=app-a-site
=== RUN   TestSuite/redis_responde
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/redis_responde
        --- PASS: TestSuiteCase (0.09s)
            --- PASS: TestSuiteCase/redis_responde (0.08s)
        PASS
        
caso container-dono/redis_responde consumidores=app-a-redis
=== RUN   TestSuite/mise_num_shell_novo
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/mise_num_shell_novo
        --- PASS: TestSuiteCase (0.32s)
            --- PASS: TestSuiteCase/mise_num_shell_novo (0.31s)
        PASS
        
caso container-dono/mise_num_shell_novo consumidores=app-a-node
=== RUN   TestSuite/check_nao_muda_o_host
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/check_nao_muda_o_host
        --- PASS: TestSuiteCase (5.73s)
            --- PASS: TestSuiteCase/check_nao_muda_o_host (5.72s)
        PASS
        
caso container-dono/check_nao_muda_o_host consumidores=app-a-check
=== RUN   TestSuite/cache_do_mise
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/cache_do_mise
        --- PASS: TestSuiteCase (1.03s)
            --- PASS: TestSuiteCase/cache_do_mise (1.02s)
        PASS
        
caso container-dono/cache_do_mise consumidores=app-a-check
=== RUN   TestSuite/install_interrompido
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/install_interrompido
            cases_test.go:66: service/redis: killed na tentativa 1
            cases_test.go:66: site/fixture-a.test: killed na tentativa 1
            cases_test.go:66: site/fixture-a.test: killed na tentativa 1
        --- PASS: TestSuiteCase (11.72s)
            --- PASS: TestSuiteCase/install_interrompido (11.71s)
        PASS
        
caso container-dono/install_interrompido consumidores=app-a-redis,app-a-site
=== RUN   TestSuite/install_cortado_no_apt
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/install_cortado_no_apt
        === RUN   TestSuiteCase/install_cortado_no_apt/terminated
            interrupt_test.go:178: service/redis: terminated na tentativa 1
                devstack: interrompido; esperando a ação em andamento terminar (um comando de root pode ir até o limite dele)
                {"schema":1,"command":"install","exit":2,"items":[{"id":"plan","state":"ok","label":"plano","detail":"create service/redis: pedido: min=\"7\" run=\"started\"; não existe","data":{"create":"1","rewrite":"0","start":"0"}},{"id":"package/acl","state":"ok","data":{"changed":"false"}},{"id":"ca/local","state":"ok","data":{"changed":"false"}},{"id":"tool/node","state":"ok","data":{"changed":"false"}},{"id":"service/nginx","state":"ok","data":{"changed":"false"}},{"id":"service/redis","state":"unverified","detail":"create interrompido: instalar o pacote redis-server: context canceled"},{"id":"site/fixture-a.test","state":"skip","detail":"não aplicado: parou em service/redis"}]}
            interrupt_test.go:179: dpkg vivo na saída do install: --unpack false, --configure false; apt-get false
        === RUN   TestSuiteCase/install_cortado_no_apt/killed
            interrupt_test.go:178: service/redis: killed na tentativa 1
            interrupt_test.go:179: dpkg vivo na saída do install: --unpack true, --configure false; apt-get true
            interrupt_test.go:182: dpkg --audit:
                The following packages have been unpacked but not yet configured.
                They must be configured using dpkg --configure or the configure
                menu option in dselect for them to work:
                 redis-server         Persistent key-value database with network interface
                 redis-tools          Persistent key-value database with network interface (cli
        --- PASS: TestSuiteCase (49.99s)
            --- PASS: TestSuiteCase/install_cortado_no_apt (49.98s)
                --- PASS: TestSuiteCase/install_cortado_no_apt/terminated (35.21s)
                --- PASS: TestSuiteCase/install_cortado_no_apt/killed (14.77s)
        PASS
        
caso container-dono/install_cortado_no_apt consumidores=app-a-redis
=== RUN   TestSuite/chave_nunca_exposta
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/chave_nunca_exposta
            cases_test.go:66: 10 gravações, 1194710 olhadas
        --- PASS: TestSuiteCase (6.22s)
            --- PASS: TestSuiteCase/chave_nunca_exposta (6.21s)
        PASS
        
caso container-dono/chave_nunca_exposta consumidores=app-a-site
=== RUN   TestSuite/outros_sites_do_nginx
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/outros_sites_do_nginx
        --- PASS: TestSuiteCase (0.28s)
            --- PASS: TestSuiteCase/outros_sites_do_nginx (0.27s)
        PASS
        
caso container-dono/outros_sites_do_nginx consumidores=app-a-site
=== RUN   TestSuite/servidor_padrao
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/servidor_padrao
        --- PASS: TestSuiteCase (0.38s)
            --- PASS: TestSuiteCase/servidor_padrao (0.37s)
        PASS
        
caso container-dono/servidor_padrao consumidores=app-a-site
=== RUN   TestSuite/nginx_reprova_o_site
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/nginx_reprova_o_site
        --- PASS: TestSuiteCase (1.38s)
            --- PASS: TestSuiteCase/nginx_reprova_o_site (1.38s)
        PASS
        
caso container-dono/nginx_reprova_o_site consumidores=app-a-site
=== RUN   TestSuite/pasta_pessoal_fechada_de_novo
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/pasta_pessoal_fechada_de_novo
        --- PASS: TestSuiteCase (0.34s)
            --- PASS: TestSuiteCase/pasta_pessoal_fechada_de_novo (0.33s)
        PASS
        
caso container-dono/pasta_pessoal_fechada_de_novo consumidores=app-a-site
=== RUN   TestSuite/ca_trocada
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/ca_trocada
        --- PASS: TestSuiteCase (16.42s)
            --- PASS: TestSuiteCase/ca_trocada (16.42s)
        PASS
        
caso container-dono/ca_trocada consumidores=app-a-site
=== RUN   TestSuite/reload_recusado
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/reload_recusado
        --- PASS: TestSuiteCase (32.14s)
            --- PASS: TestSuiteCase/reload_recusado (32.13s)
        PASS
        
caso container-dono/reload_recusado consumidores=app-a-site
=== RUN   TestSuite/umask_fechada
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/umask_fechada
        --- PASS: TestSuiteCase (14.46s)
            --- PASS: TestSuiteCase/umask_fechada (14.45s)
        PASS
        
caso container-dono/umask_fechada consumidores=app-a-site,app-a-redis
=== RUN   TestSuite/root_cancelado
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/root_cancelado
        === RUN   TestSuiteCase/root_cancelado/sudo_repassa_o_sinal
            root_test.go:55: Sudo version 1.9.17p2
                Sudoers policy plugin version 1.9.17p2
                Sudoers file grammar version 50
                Sudoers I/O plugin version 1.9.17p2
                Sudoers audit plugin version 1.9.17p2
            root_test.go:58: sudo em execução, uid real, efetivo, salvo e de arquivo: Uid:	1002	0	0	0
            root_test.go:61: o usuário comum manda sinal ao sudo: erro = <nil>
        === RUN   TestSuiteCase/root_cancelado/comando_que_acaba
            root_test.go:88: o Run voltou 8.648s depois do cancelamento
        === RUN   TestSuiteCase/root_cancelado/filho_que_ignora_o_sigterm
            root_test.go:88: o Run voltou 12.639s depois do cancelamento
        === RUN   TestSuiteCase/root_cancelado/neto_que_ignora_o_sigterm
            root_test.go:88: o Run voltou 14.64s depois do cancelamento
        --- PASS: TestSuiteCase (36.11s)
            --- PASS: TestSuiteCase/root_cancelado (36.10s)
                --- PASS: TestSuiteCase/root_cancelado/sudo_repassa_o_sinal (0.12s)
                --- PASS: TestSuiteCase/root_cancelado/comando_que_acaba (8.66s)
                --- PASS: TestSuiteCase/root_cancelado/filho_que_ignora_o_sigterm (12.66s)
                --- PASS: TestSuiteCase/root_cancelado/neto_que_ignora_o_sigterm (14.66s)
        PASS
        
=== RUN   TestSuite/porta_443_ocupada
    cases_test.go:84: 
        === RUN   TestSuiteCase
        === RUN   TestSuiteCase/porta_443_ocupada
        --- PASS: TestSuiteCase (14.10s)
            --- PASS: TestSuiteCase/porta_443_ocupada (14.09s)
        PASS
        
caso container-dono/porta_443_ocupada consumidores=app-a-site
e2e/suite: ambiente container-dono: 18 casos executados
--- PASS: TestSuite (235.42s)
    --- PASS: TestSuite/fixture_validate (0.04s)
    --- PASS: TestSuite/site_com_cadeado (44.51s)
    --- PASS: TestSuite/redis_responde (0.10s)
    --- PASS: TestSuite/mise_num_shell_novo (0.33s)
    --- PASS: TestSuite/check_nao_muda_o_host (5.74s)
    --- PASS: TestSuite/cache_do_mise (1.04s)
    --- PASS: TestSuite/install_interrompido (11.73s)
    --- PASS: TestSuite/install_cortado_no_apt (50.00s)
    --- PASS: TestSuite/chave_nunca_exposta (6.23s)
    --- PASS: TestSuite/outros_sites_do_nginx (0.29s)
    --- PASS: TestSuite/servidor_padrao (0.39s)
    --- PASS: TestSuite/nginx_reprova_o_site (1.40s)
    --- PASS: TestSuite/pasta_pessoal_fechada_de_novo (0.35s)
    --- PASS: TestSuite/ca_trocada (16.43s)
    --- PASS: TestSuite/reload_recusado (32.15s)
    --- PASS: TestSuite/umask_fechada (14.47s)
    --- PASS: TestSuite/root_cancelado (36.12s)
    --- PASS: TestSuite/porta_443_ocupada (14.11s)
=== RUN   TestSuiteCase
--- PASS: TestSuiteCase (0.00s)
=== RUN   TestCaseLines
=== RUN   TestCaseLines/passa
=== RUN   TestCaseLines/sem_consumidor
=== RUN   TestCaseLines/falha
=== RUN   TestCaseLines/subteste_falha
=== RUN   TestCaseLines/limpeza_falha
=== RUN   TestCaseLines/pulado
=== RUN   TestCaseLines/panico
=== RUN   TestCaseLines/panico_na_limpeza
=== RUN   TestCaseLines/paralelo_falha
=== RUN   TestCaseLines/sai_com_zero
=== RUN   TestCaseLines/filho_nao_roda
=== RUN   TestCaseLines/neto_segura_a_saida
=== RUN   TestCaseLines/forja
=== RUN   TestCaseLines/id_com_caixa
=== RUN   TestCaseLines/id_com_quebra
=== RUN   TestCaseLines/id_vazio
=== RUN   TestCaseLines/id_repetido
=== RUN   TestCaseLines/nome_com_espaço
=== RUN   TestCaseLines/depois
--- PASS: TestCaseLines (0.95s)
    --- PASS: TestCaseLines/passa (0.03s)
    --- PASS: TestCaseLines/sem_consumidor (0.03s)
    --- PASS: TestCaseLines/falha (0.03s)
    --- PASS: TestCaseLines/subteste_falha (0.03s)
    --- PASS: TestCaseLines/limpeza_falha (0.03s)
    --- PASS: TestCaseLines/pulado (0.03s)
    --- PASS: TestCaseLines/panico (0.03s)
    --- PASS: TestCaseLines/panico_na_limpeza (0.03s)
    --- PASS: TestCaseLines/paralelo_falha (0.03s)
    --- PASS: TestCaseLines/sai_com_zero (0.03s)
    --- PASS: TestCaseLines/filho_nao_roda (0.03s)
    --- PASS: TestCaseLines/neto_segura_a_saida (0.54s)
    --- PASS: TestCaseLines/forja (0.03s)
    --- PASS: TestCaseLines/id_com_caixa (0.01s)
    --- PASS: TestCaseLines/id_com_quebra (0.01s)
    --- PASS: TestCaseLines/id_vazio (0.01s)
    --- PASS: TestCaseLines/id_repetido (0.01s)
    --- PASS: TestCaseLines/nome_com_espaço (0.01s)
    --- PASS: TestCaseLines/depois (0.01s)
=== RUN   TestCaseLinesChild
--- PASS: TestCaseLinesChild (0.00s)
=== RUN   TestLinesCase
--- PASS: TestLinesCase (0.00s)
PASS
e2e/linux: suíte passou
EOF
