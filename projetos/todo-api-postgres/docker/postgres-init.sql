-- Executado pelo Postgres só na PRIMEIRA inicialização (quando o volume está vazio).
-- Cria um banco separado para os testes, para eles não apagarem os dados de desenvolvimento.
CREATE DATABASE todo_test;
